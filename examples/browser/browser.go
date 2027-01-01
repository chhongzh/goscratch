package browser

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"

	rt "github.com/chhongzh/goscratch/runtime"
	"github.com/pkg/browser"
)

func OpenURL(_ context.Context, thread *rt.Thread, address rt.Value) error {
	raw := address.String()
	target, err := url.Parse(raw)
	if err != nil || (target.Scheme != "http" && target.Scheme != "https") || target.Hostname() == "" || target.User != nil || strings.Contains(raw, `\`) {
		return errors.New("browser: expected an absolute HTTP or HTTPS URL without credentials")
	}

	return thread.Await(func(ctx context.Context) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := browser.OpenURL(target.String()); err != nil {
			return fmt.Errorf("open browser: %w", err)
		}
		return nil
	})
}
