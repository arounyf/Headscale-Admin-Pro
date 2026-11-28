package hscontrol

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

// 保存 DNS 设置时只改 magic_dns/base_domain/nameservers.global/search_domains，
// split 和 extra_records 必须原样保留，且不能产生重复键（ruamel 会直接报错，
// 容器起不来）。
func TestPanelWriteDNSBlock(t *testing.T) {
	cases := []struct {
		name string
		in   string
	}{
		{
			name: "出厂配置",
			in: `server_url: https://hs.example.com
dns:
  magic_dns: true
  base_domain: example.com
  nameservers:
    global:
    - 1.1.1.1
    split: {}
  search_domains: []
  extra_records: []

unix_socket: /var/run/headscale/headscale.sock
`,
		},
		{
			name: "带 split 与 extra_records",
			in: `dns:
  magic_dns: true
  base_domain: example.com
  nameservers:
    global:
    - 1.1.1.1
    split:
      corp.test:
      - 10.0.0.1
  search_domains:
  - old.example.com
  extra_records:
  - name: "x.test"
    type: "A"
    value: "100.64.0.1"

unix_socket: /tmp/headscale.sock
`,
		},
		{
			name: "没有 dns 段",
			in: `server_url: https://hs.example.com
unix_socket: /tmp/headscale.sock
`,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "config.yaml")
			if err := os.WriteFile(path, []byte(tc.in), 0o644); err != nil {
				t.Fatal(err)
			}
			if err := panelWriteDNSBlock(path, true, "example.com", []string{"1.1.1.1", "8.8.8.8"}, []string{"corp.example.com"}); err != nil {
				t.Fatal(err)
			}
			raw, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if n := strings.Count(string(raw), "search_domains:"); n != 1 {
				t.Fatalf("search_domains 出现 %d 次:\n%s", n, raw)
			}

			var cfg map[string]any
			if err := yaml.Unmarshal(raw, &cfg); err != nil {
				t.Fatalf("YAML 不合法: %v\n%s", err, raw)
			}

			dns, _ := cfg["dns"].(map[string]any)
			if dns == nil {
				t.Fatalf("dns 段丢失:\n%s", raw)
			}
			if dns["magic_dns"] != true || dns["base_domain"] != "example.com" {
				t.Fatalf("magic_dns/base_domain 不对: %#v", dns)
			}

			ns, _ := dns["nameservers"].(map[string]any)
			global, _ := ns["global"].([]any)
			if len(global) != 2 {
				t.Fatalf("global 不对: %#v", ns)
			}
			domains, _ := dns["search_domains"].([]any)
			if len(domains) != 1 || domains[0] != "corp.example.com" {
				t.Fatalf("search_domains 不对: %#v", dns["search_domains"])
			}
			if _, ok := cfg["unix_socket"]; !ok && tc.name != "没有 dns 段" {
				t.Fatalf("后面的键丢了:\n%s", raw)
			}
			if tc.name == "带 split 与 extra_records" {
				split, _ := ns["split"].(map[string]any)
				if _, ok := split["corp.test"]; !ok {
					t.Fatalf("split 被清空了: %#v", ns["split"])
				}
				extra, _ := dns["extra_records"].([]any)
				if len(extra) != 1 {
					t.Fatalf("extra_records 被清空了: %#v", dns["extra_records"])
				}
			}
		})
	}
}
