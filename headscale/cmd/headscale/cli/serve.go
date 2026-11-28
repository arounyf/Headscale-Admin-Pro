package cli

import (
	"errors"
	"fmt"
	"net/http"

	"github.com/rs/zerolog/log"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
	"github.com/tailscale/squibble"
)

func init() {
	rootCmd.AddCommand(serveCmd)
}

var serveCmd = &cobra.Command{
	Use:   "serve",
	Short: "Launches the headscale server",
	RunE: func(cmd *cobra.Command, args []string) error {
		// admin_url 已不再被面板使用（注册页由 server_url/register/<id> 提供）。
		// 旧配置里如果还留着，注册链接会被指到别处，这里明确提示一次。
		if u := viper.GetString("admin_url"); u != "" {
			log.Warn().
				Str("admin_url", u).
				Msg("admin_url is no longer used; the registration page is served from server_url")
		}

		app, err := newHeadscaleServerWithConfig()
		if err != nil {
			if squibbleErr, ok := errors.AsType[squibble.ValidationError](err); ok {
				fmt.Printf("SQLite schema failed to validate:\n")
				fmt.Println(squibbleErr.Diff)
			}

			return fmt.Errorf("initializing: %w", err)
		}

		err = app.Serve()
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			return fmt.Errorf("headscale ran into an error and had to shut down: %w", err)
		}

		return nil
	},
}
