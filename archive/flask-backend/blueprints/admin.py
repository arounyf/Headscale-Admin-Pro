from flask_login import login_required, current_user
from login_setup import role_required
from flask import Blueprint, render_template, current_app, request, json, session
from utils import get_server_net, get_headscale_pid, get_headscale_version



bp = Blueprint("admin", __name__, url_prefix='/admin')


def _read_dns_config():
    """现读 headscale config.yaml 的 dns 段。

    不能用 config_loader 里那份：它在进程启动时加载一次，而设置页保存后
    文件会变，再拿旧值渲染就会显示回旧内容。
    """
    try:
        from ruamel.yaml import YAML
        yaml = YAML(typ='safe', pure=True)
        with open('/etc/headscale/config.yaml', 'r') as f:
            cfg = yaml.load(f) or {}
        return cfg.get('dns') or {}
    except Exception:
        return {}




@bp.route('/')
@login_required
def admin():
    # 定义每个菜单项及其对应的可访问角色

    menu_items = {
        'console': {'html': '<dd data-name="console" class="layui-this"><a lay-href="console"><i class="layui-icon layui-icon-console"></i>控制台</a></dd>', 'roles': ['manager']},
        'user': {'html': '<dd data-name="console"><a lay-href="user"><i class="layui-icon layui-icon-user"></i>用户</a></dd>', 'roles': ['manager']},
        'node': {'html': '<dd data-name="console"><a lay-href="node"><i class="layui-icon layui-icon-website"></i>节点</a></dd>', 'roles': ['manager', 'user']},
        'route': {'html': '<dd data-name="console"><a lay-href="route"><i class="layui-icon layui-icon-senior"></i>路由</a></dd>', 'roles': ['manager', 'user']},
        'acl': {'html': '<dd data-name="console"><a lay-href="acl"><i class="layui-icon layui-icon-auz"></i>ACL</a></dd>','roles': ['manager']},
        'preauthkey': {'html': '<dd data-name="console"><a lay-href="preauthkey"><i class="layui-icon layui-icon-key"></i>密钥</a></dd>','roles': ['manager', 'user']},
        'deploy': {'html': '<dd data-name="console"><a lay-href="deploy"><i class="layui-icon layui-icon-fonts-code"></i>指令</a></dd>', 'roles': ['manager', 'user']},
        'help': {'html': '<dd data-name="console"><a lay-href="help"><i class="layui-icon layui-icon-read"></i>文档</a></dd>', 'roles': ['manager', 'user']},
        'set': {'html': '<dd data-name="console"><a lay-href="set"><i class="layui-icon layui-icon-set"></i>设置</a></dd>', 'roles': ['manager']},
        'log': {'html': '<dd data-name="console"><a lay-href="log"><i class="layui-icon layui-icon-form"></i>日志</a></dd>', 'roles': ['manager', 'user']}
    }


    role = current_user.role
    if(role == "manager"):
        default_page = "console"
    else:
        default_page = "node"
    menu_html = "".join(item['html'] for item in menu_items.values() if role in item['roles'])
    hs_running = 'running' if get_headscale_pid() else 'stopped'
    hs_version = get_headscale_version() or ''
    user_mode = session.get('user_mode', 'admin')
    return render_template('admin/index.html', menu_html=menu_html, default_page=default_page, hs_running=hs_running, user_mode=user_mode, hs_version=hs_version)



@bp.route('/console')
@login_required
@role_required("manager")
def console():
    return render_template('admin/console.html')



@bp.route('/user')
@login_required
@role_required("manager")
def user():
    return render_template('admin/user.html')





@bp.route('/node')
@login_required
def node():
    print(request.url)
    return render_template('admin/node.html',current_user=current_user )


@bp.route('/route')
@login_required
def route():
    return render_template('admin/route.html')


@bp.route('/deploy')
@login_required
def deploy():
    server_url = current_app.config['SERVER_URL']
    admin_url = current_app.config.get('ADMIN_URL', '')
    return render_template('admin/deploy.html',server_url = server_url)


@bp.route('/help')
@login_required
def help():
    return render_template('admin/help.html')



@bp.route('/acl')
@login_required
@role_required("manager")
def acl():
    return render_template('admin/acl.html')


@bp.route('preauthkey')
@login_required
def preauthkey():
    return render_template('admin/preauthkey.html')


@bp.route('log')
@login_required
def log():
    return render_template('admin/log.html')


@bp.route('info')
@login_required
def info():
    name = current_user.name
    cellphone = current_user.cellphone
    email = current_user.email
    node = current_user.node
    route = current_user.route
    # 没设到期的用户 expire 是 NULL，直接丢给模板会渲染成字符串 "None"
    expire = current_user.expire or ''

    if (route == "1"):
        route = "checked"
    else:
        route = ""

    return render_template('admin/info.html', name = name,
                            cellphone = cellphone,
                            email = email,
                            node = node,
                            route = route,
                            expire = expire
                           )




@bp.route('set')
@login_required
def set():
    apikey = current_app.config['BEARER_TOKEN']
    server_url = current_app.config['SERVER_URL']
    admin_url = current_app.config.get('ADMIN_URL', '')
    server_net = current_app.config['SERVER_NET']
    default_reg_days = current_app.config['DEFAULT_REG_DAYS']
    default_node_count = current_app.config['DEFAULT_NODE_COUNT']
    open_user_reg = current_app.config['OPEN_USER_REG']

    options_html = ""
    for interface in get_server_net()["network_interfaces"]:
        if interface == server_net:
            options_html += f'<option value="{interface}" selected>{interface}</option>\n'
        else:
            options_html += f'<option value="{interface}">{interface}</option>\n'





    open_reg_checked = 'checked' if open_user_reg == 'on' else ''
    hs_status_checked = 'checked' if get_headscale_pid() else ''

    email_verify_reg = 'checked' if current_app.config.get('EMAIL_VERIFY_REG', 'off') == 'on' else ''
    smtp_ssl = 'checked' if str(current_app.config.get('SMTP_SSL', 'true')).lower() in ('true', '1', 'on') else ''
    user_mode_checked = 'checked' if session.get('user_mode', 'admin') == 'user' else ''

    # DNS 段每次请求现读：它可能在页面上刚被改过，用启动时缓存的那份会显示旧值
    dns_cfg = _read_dns_config()
    dns_servers = dns_cfg.get('nameservers') or {}
    magic_dns_checked = 'checked' if dns_cfg.get('magic_dns') else ''
    base_domain = dns_cfg.get('base_domain') or ''
    nameservers_text = '\n'.join(dns_servers.get('global') or [])
    search_domains_text = '\n'.join(dns_cfg.get('search_domains') or [])

    return render_template('admin/set.html',apikey = apikey,
                               server_url = server_url,
                               admin_url = admin_url,
                               server_net = options_html,
                               default_reg_days = default_reg_days,
                               default_node_count = default_node_count,
                               open_user_reg = open_reg_checked,
                               version = get_headscale_version(),
                               smtp_host = current_app.config.get('SMTP_HOST', ''),
                               smtp_port = current_app.config.get('SMTP_PORT', '465'),
                               smtp_user = current_app.config.get('SMTP_USER', ''),
                               smtp_password = current_app.config.get('SMTP_PASSWORD', ''),
                               smtp_from = current_app.config.get('SMTP_FROM', ''),
                               smtp_from_name = current_app.config.get('SMTP_FROM_NAME', ''),
                               smtp_ssl = smtp_ssl,
                               email_verify_reg = email_verify_reg,
                               headscale_status = hs_status_checked,
                               user_mode_checked = user_mode_checked,
                               tianapi_key = current_app.config.get('TIANAPI_KEY', ''),
                               ip_api_source = current_app.config.get('IP_API_SOURCE', 'none'),
                               magic_dns_checked = magic_dns_checked,
                               base_domain = base_domain,
                               nameservers_text = nameservers_text,
                               search_domains_text = search_domains_text,
                           )



@bp.route('password')
@login_required
def password():
    return render_template('admin/password.html')


