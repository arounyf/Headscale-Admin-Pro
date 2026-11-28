package cli

import (
	"os"
	"path/filepath"

	"github.com/rs/zerolog/log"
)

const (
	defaultConfigDir    = "/etc/headscale"
	defaultConfigSource = "/etc/headscale-default"
)

// bootstrapDefaultConfig 在配置文件不存在时，用镜像内置的模板生成一份
// 开箱可用的配置（config.yaml / derp.yaml / acl.hujson）。
//
// 以前这一步由 init.sh 在容器启动时做。现在只有镜像提供模板目录时才生效，
// 用户显式指定了 --config / HEADSCALE_CONFIG、或配置文件已存在，都不动。
// 模板缺失（比如直接跑二进制）时静默跳过，headscale 会退回默认值启动。
func bootstrapDefaultConfig() {
	target := filepath.Join(defaultConfigDir, "config.yaml")
	if _, err := os.Stat(target); err == nil {
		return
	}

	entries, err := os.ReadDir(defaultConfigSource)
	if err != nil {
		return
	}

	if err := os.MkdirAll(defaultConfigDir, 0o755); err != nil { //nolint:noinlineerr
		log.Warn().Err(err).Str("dir", defaultConfigDir).Msg("cannot create config dir")

		return
	}

	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}

		src := filepath.Join(defaultConfigSource, entry.Name())
		dst := filepath.Join(defaultConfigDir, entry.Name())

		// 只补缺失的文件：升级时不要把用户改过的配置覆盖掉
		if _, err := os.Stat(dst); err == nil {
			continue
		}

		b, err := os.ReadFile(src)
		if err != nil {
			continue
		}

		if err := os.WriteFile(dst, b, 0o644); err != nil { //nolint:noinlineerr
			log.Warn().Err(err).Str("path", dst).Msg("cannot write default config")

			continue
		}

		log.Info().Str("path", dst).Msg("created default config")
	}
}
