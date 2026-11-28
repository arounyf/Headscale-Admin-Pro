import re
import datetime
import json
import requests
from flask_login import current_user, login_required
from blueprints.auth import register_node
from exts import SqliteDB
from login_setup import role_required
from flask import Blueprint, request
from utils import res, table_res, to_request, is_user_mode, api_ts

bp = Blueprint("node", __name__, url_prefix='/api/node')


def _headscale_msg(text):
    """把 headscale REST 的错误体还原成一句话。

    网关回的是 {"code":3,"message":"...","details":[]}，原样甩给前端只会
    显示一整段 JSON。标签相关的错误再补一句该去哪儿修 —— 这是打标失败
    最常见的原因，光看 headscale 那句英文不容易反应过来。
    """
    msg = ''
    try:
        body = json.loads(text or '')
        if isinstance(body, dict):
            msg = body.get('message') or ''
    except (TypeError, ValueError):
        pass

    if not msg:
        msg = (text or '').strip() or 'headscale 未返回错误信息'

    if 'requested tags' in msg and 'invalid or not permitted' in msg:
        msg += '（该标签需要先在 ACL 的 tagOwners 里声明）'

    return msg


@bp.route('/register', methods=['POST'])
@login_required
def register():
    """通过 nodekey 调用 headscale API 注册节点"""
    from blueprints.auth import register_node
    nodekey = request.form.get('nodekey', '')
    if not nodekey:
        return res('1', '缺少 nodekey', '')
    return register_node(nodekey)




@bp.route('/getNodes')
@login_required
def getNodes():
    search_name= request.args.get('search_name',default='')
    print(search_name)

    if current_user.name == 'admin' and not is_user_mode():
        if search_name != "":
            user_name = search_name
        else:
            user_name = ""
    else:
        user_name = current_user.name

    


    url = f'/api/v1/node?user={user_name}'
    response = to_request('GET', url)

    if response['code'] == '0':
        # 解析返回的节点数据
        data = json.loads(response['data'])
        nodes = data.get('nodes', [])
        total_count = len(nodes)
        
        # 批量查 host_info
        host_map = {}
        if nodes:
            nids = [int(n['id']) for n in nodes]
            ph = ','.join(['?']*len(nids))
            with SqliteDB() as cur:
                cur.execute(f"SELECT id,host_info FROM nodes WHERE id IN({ph}) AND host_info!=''", nids)
                for row in cur.fetchall():
                    host_map[row['id']] = json.loads(row['host_info'])

        nodes_list = []
        for node in nodes:
            hid = host_map.get(int(node['id']), {})
            routes = node.get('approvedRoutes', [])
            isExit = any(r in ('0.0.0.0/0','::/0') for r in routes)
            hasSub = any(r not in ('0.0.0.0/0','::/0') for r in routes)
            nodes_list.append({
                'id': node['id'],
                'userName': (node.get('user') or {}).get('name', '-'),
                # 标签即身份：有标签的节点归属标签，API 里 user 会固定返回
                # 伪用户 tagged-devices。前端据此把用户列换成标签。
                'tags': node.get('tags') or [],
                'isTagged': bool(node.get('tags')),
                'name': node['givenName'],
                'ip': ', '.join(node['ipAddresses']),
                # 这两列走 API，不是走库，所以用 api_ts 而不是 display_ts。
                # 以前是裸透传 API 的原始 ISO 串（'2026-10-06T06:10:08.123Z'）——
                # 列表页目前没有时间列所以没露出来，但那是**另一套格式**，谁给列表
                # 加个时间列就会看到 UTC 原始串，跟详情页的北京墙钟对不上。
                'lastTime': api_ts(node['lastSeen']),
                'createTime': api_ts(node['createdAt']),
                'OS': hid.get('OS',''),
                'Client': hid.get('IPNVersion',''),
                'online': node['online'],
                'isExitNode': isExit,
                'hasSubnets': hasSub,
                'approvedRoutes': ', '.join(routes),
            })
        
        return table_res('0', '获取成功', nodes_list, total_count, len(nodes_list))
    else:
        return res(response['code'], response['msg'])




def _user_stats():
    """按用户汇总节点数/在线数/路由数。返回 (列表, 节点总数)；失败时返回 (None, 错误响应)。"""
    if is_user_mode():
        url = f'/api/v1/node?user={current_user.name}'
    else:
        url = '/api/v1/node'

    response = to_request('GET', url)
    if response['code'] != '0':
        return None, response

    nodes = json.loads(response['data']).get('nodes', [])
    user_stats = {}

    for node in nodes:
        user_name = node.get('user', {}).get('name', '未知用户')
        if user_name not in user_stats:
            user_stats[user_name] = {'name': user_name, 'online': 0, 'nodes': 0, 'routes': 0}

        user_stats[user_name]['nodes'] += 1
        if node.get('online', False):
            user_stats[user_name]['online'] += 1
        user_stats[user_name]['routes'] += len(node.get('approvedRoutes', []) or [])

    result_list = sorted(user_stats.values(), key=lambda x: x['online'], reverse=True)
    return result_list, len(nodes)


@bp.route('/topNodes')
@login_required
@role_required("manager")
def topNodes():
    result_list, total = _user_stats()
    if result_list is None:
        return res(total['code'], total['msg'])
    return table_res('0', '获取成功', result_list, total, len(result_list))


@bp.route('/usage')
@login_required
@role_required("manager")
def usage():
    """首页「使用情况」：直接转发 headscale 的 /api/v1/usage。

    聚合放在 headscale 侧：节点数据在它的 state 里，DERP 按客户端统计在它的
    DERP server 里，一次就能算完。Flask 只做字段名适配（camelCase -> 面板字段），
    不再自己查库、读流量文件。
    """
    response = to_request('GET', '/api/v1/usage')
    if response['code'] != '0':
        return res(response['code'], response['msg'])

    data = json.loads(response['data'])

    def num(v):
        # protojson 把 uint64 序列化成字符串（避免 JS 精度问题），转回数字
        try:
            return int(v)
        except (TypeError, ValueError):
            return 0

    rows = []
    for u in data.get('users') or []:
        rows.append({
            'name': u.get('name', ''),
            'online': num(u.get('onlineNodes')),
            'nodes': num(u.get('nodes')),
            'routes': num(u.get('routes')),
            'derp_sent': num(u.get('derpSent')),
            'derp_recv': num(u.get('derpRecv')),
        })

    return table_res('0', '获取成功', rows, len(rows), len(rows))


@bp.route('/delete', methods=['POST'])
@login_required
def delete():
    node_id = request.form.get('NodeId')

    url = f'/api/v1/node/{node_id}'

    with SqliteDB() as cursor:
        user_id = cursor.execute("SELECT user_id FROM nodes WHERE id =? ", (node_id,)).fetchone()[0]
    if user_id == current_user.id or current_user.role == 'manager':
        response = to_request('DELETE', url)
        if response['code'] == '0':
            return res('0', '删除成功', response['data'])
        else:
            return res(response['code'], response['msg'])
    else:
        return res('1', '非法请求')








@bp.route('/rename', methods=['POST'])
@login_required
def rename():

    node_id = request.form.get('nodeId')
    node_name = request.form.get('nodeName')

    if not node_name or not re.fullmatch(r'[a-zA-Z0-9._-]+', node_name):
        return res('1', '节点名称仅允许字母、数字、点、下划线和连字符')

    url = f'/api/v1/node/{node_id}/rename/{node_name}'

    with SqliteDB() as cursor:
        user_id = cursor.execute("SELECT user_id FROM nodes WHERE id =? ",(node_id,)).fetchone()[0]
    if user_id == current_user.id or current_user.role == 'manager':
        response = to_request('POST',url)
        if response['code'] == '0':
            return res('0', '更新成功', response['data'])
        else:
            return res(response['code'], response['msg'])
    else:
        return res('1', '非法请求')

@bp.route('/tag_options')
@login_required
@role_required("manager")
def tag_options():
    """返回 ACL 里已声明的标签，供打标签弹窗下拉选择。

    数据来自 headscale 的 GET /api/v1/policy（结构化的 tags 字段），不读
    ACL 文件：policy.mode 为 database 时文件根本不是权威来源。
    """
    response = to_request('GET', '/api/v1/policy')
    if response['code'] != '0':
        return res(response['code'], _headscale_msg(response['msg']), [])

    try:
        tags = json.loads(response['data']).get('tags') or []
    except (TypeError, ValueError):
        tags = []

    return res('0', '获取成功', tags)


@bp.route('/set_tags', methods=['POST'])
@login_required
@role_required("manager")
def set_tags():
    """给节点设置标签（整体替换，不是追加）。

    标签即身份：设置之后节点归属标签、不再属于任何用户，而且不可逆 ——
    headscale 明确不支持把 tagged 节点转回用户归属。它会因此从原用户的
    节点列表里消失（列表按 user 过滤），ACL 里的 autogroup:self 也不再
    覆盖它，必须另外写 tag 规则。

    headscale 的 SetTags 只校验「标签在策略的 tagOwners 里存在」，**不校验
    调用者是谁**，所以权限只能由这里守住。只给管理员。
    """
    if is_user_mode():
        return res('1', '用户模式下不能修改节点标签')

    node_id = request.form.get('node_id') or request.form.get('NodeId') or ''
    try:
        node_id = int(node_id)
    except (TypeError, ValueError):
        return res('1', '节点 ID 不合法')

    # 前端传逗号分隔的一串；重复字段也接受。
    raw_tags = request.form.getlist('tags[]') or request.form.getlist('tags')
    if len(raw_tags) == 1:
        raw_tags = re.split(r'[,\s]+', raw_tags[0])

    tags = []
    for tag in raw_tags:
        tag = tag.strip()
        if not tag:
            continue
        # 与 headscale 的 validateTag 保持一致，让错误在面板侧先说清楚。
        if not tag.startswith('tag:'):
            return res('1', f'标签必须以 tag: 开头：{tag}')
        if tag != tag.lower() or len(tag.split()) > 1:
            return res('1', f'标签必须全小写且不含空格：{tag}')
        if tag not in tags:
            tags.append(tag)

    if not tags:
        return res('1', '至少需要一个标签 —— headscale 不允许把节点标签清空')

    response = to_request('POST', f'/api/v1/node/{node_id}/tags', data={'tags': tags})
    if response['code'] != '0':
        return res(response['code'], _headscale_msg(response['msg']))

    return res('0', '标签已更新', response['data'])


@bp.route('/node_info', methods=['GET', 'POST'])
@login_required
def node_info():
    """通过节点 ID 取详情，数据全部来自 headscale 的 API。

    以前这一页 SELECT 面板库里的 nodes 表，拿的是 headscale **周期性落盘的快照**：
    同一个 lastSeen，走库比走 API 旧 23 分钟（实测）。一个事实两个来源、两个值，
    而且库那个是旧的。

    顺带修掉的是格式：那一版用 display_ts 格式化 headscale 的列。display_ts 里
    那个「裸值就当北京墙钟」的兜底分支是给**面板自有列**做历史迁移用的，用在
    headscale 的列上只会掩盖问题（它永远写带偏移的值，出现裸值就是代码坏了）。
    现在时间走 api_ts，与列表页同一个函数。
    """
    # 1. 获取请求中的 NodeId
    node_id = request.args.get('NodeId') or request.form.get('NodeId')
    
    if not node_id:
        return res("1", "缺少参数: NodeId", [])

    try:
        node_id = int(node_id)
    except ValueError:
        return res("1", "NodeId 必须是整数", [])

    # 2. 取节点
    response = to_request('GET', f'/api/v1/node/{node_id}')
    if response['code'] != '0':
        return res("1", f"未找到ID为 {node_id} 的节点", [])

    node = json.loads(response['data']).get('node') or {}
    if not node:
        return res("1", f"未找到ID为 {node_id} 的节点", [])

    user_info = node.get('user') or {}

    # 3. 权限：非管理员（或用户模式）只能看自己的节点。
    # 以前这条判断是加在 SQL 的 WHERE 里的，改走 API 之后得自己判。
    # 注意本函数没有 @role_required，普通用户也要能看自己的节点。
    if current_user.role != 'manager' or is_user_mode():
        if str(user_info.get('id', '')) != str(current_user.id):
            return res("1", f"未找到ID为 {node_id} 的节点", [])

    host = node.get('hostInfo') or {}

    # headscale 把两个地址混在一个列表里，按冒号分（IPv6 一定含冒号，IPv4 一定不含）
    addresses = node.get('ipAddresses') or []
    ipv4 = next((a for a in addresses if ':' not in a), '')
    ipv6 = next((a for a in addresses if ':' in a), '')

    formatted_item = {
        "name": node.get('givenName') or node.get('name') or '',
        "hostname": node.get('name') or '',
        "userName": user_info.get('name', '-'),
        "userEmail": user_info.get('email') or '',
        "tags": node.get('tags') or [],
        "isTagged": bool(node.get('tags')),
        "ipv4": ipv4,
        "ipv6": ipv6,
        # 时间走 api_ts，与列表页(getNodes)同一个函数、同一套格式。
        "lastSeen": api_ts(node.get('lastSeen')),
        "createdAt": api_ts(node.get('createdAt')),
        "OS": host.get('os', ''),
        "OSVersion": host.get('osVersion', ''),
        "Client": host.get('ipnVersion') or '',
        "Machine": host.get('machine', ''),
        "DeviceModel": host.get('deviceModel', ''),
        "Distro": host.get('distro', ''),
        "DistroVersion": host.get('distroVersion', ''),
        "GoVersion": host.get('goVersion', ''),
        "Desktop": host.get('desktop', False),
        "Container": host.get('container', False),
        "Userspace": host.get('userspace', False),
        "Routes": ', '.join(node.get('approvedRoutes') or []),
    }

    return res("0", "获取成功", [formatted_item])





@bp.route('/node_route_info', methods=['GET', 'POST'])
@login_required
def node_route_info():
    node_id = request.form.get('NodeId')

    with SqliteDB() as cursor:
        node = cursor.execute("SELECT user_id FROM nodes WHERE id =?", (node_id,)).fetchone()
    if not node or (node[0] != current_user.id and current_user.role != 'manager'):
        return res("1", "非法请求", [])

    url = f'/api/v1/node/{node_id}'

    response = to_request('GET', url)

    if response['code'] == '0':
        try:
            # 解析原始响应数据
            raw_data = json.loads(response['data'])
            node_data = raw_data['node']  # 提取node对象
        except (json.JSONDecodeError, KeyError) as e:
            return res("1", f"数据解析错误: {str(e)}", [])

        # 时间格式化：仅替换T为空格，去除Z
        def format_time(utc_time_str):
            if not utc_time_str:
                return ""
            return utc_time_str.replace('T', ' ').replace('Z', '')

        # 提取并保留一级路由字段（approvedRoutes和availableRoutes）
        formatted_item = { 
            # 关键路由字段（一级主要字段，突出显示）
            "approvedRoutes": node_data.get('approvedRoutes', []),  # 已批准路由
            "availableRoutes": node_data.get('availableRoutes', []),  # 可用路由 
     
        }

        data_list = [formatted_item]
        return res("0", "获取成功", data_list)

    else:
        return res("1", "请求失败", [])

@bp.route('/approve_routes', methods=['GET','POST'])
@login_required
def approve_routes():

    node_id = request.form.get('nodeId')
    routes = request.form.get('routes')

    url =  f'/api/v1/node/' + str(node_id)+'/approve_routes'
    data = {"routes": [routes]}


    with SqliteDB() as cursor:
        node = cursor.execute("SELECT user_id FROM nodes WHERE id =?", (node_id,)).fetchone()
        route = cursor.execute("SELECT route FROM users WHERE id =?", (current_user.id,)).fetchone()

    # 只能审批自己的节点。delete / rename 判的是同一件事，之前这里漏了，
    # 只查了自己的 route 开关，于是开了 route 的普通用户能审批别人的路由。
    if not node or (node[0] != current_user.id and current_user.role != 'manager'):
        return res('1', '非法请求')

    # route 开关对所有人一视同仁 —— 它管的是「谁能审批路由」，不是「谁是管理员」，
    # 所以管理员这里也不放行，只是把提示说清楚该去哪儿开。
    if not route or route[0] == "0":
        if current_user.role == 'manager':
            return res('1', '你当前无此权限，请在「用户管理」里为自己打开「路由」开关')
        return res('1', '你当前无此权限！请联系管理员')

    response = to_request('POST',url,data)

    if response['code'] == '0':
        return res('0', '提交成功', response['data'])
    else:
        return res(response['code'], response['msg'])



