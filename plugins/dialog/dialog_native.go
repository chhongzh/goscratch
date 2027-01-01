//go:build windows || (((darwin && !ios) || (linux && !android)) && cgo)

package dialog

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"

	rt "github.com/chhongzh/goscratch/runtime"
	native "github.com/sqweek/dialog"
)

func Info(_ context.Context, _ *rt.Thread, message, title rt.Value) error {
	builder, err := messageDialog(message, title)
	if err != nil {
		return err
	}
	builder.Info()
	return nil
}

func Error(_ context.Context, _ *rt.Thread, message, title rt.Value) error {
	builder, err := messageDialog(message, title)
	if err != nil {
		return err
	}
	builder.Error()
	return nil
}

func Confirm(_ context.Context, _ *rt.Thread, message, title rt.Value) (bool, error) {
	builder, err := messageDialog(message, title)
	if err != nil {
		return false, err
	}
	return builder.YesNo(), nil
}

func OpenFile(context.Context, *rt.Thread) (rt.Value, error) {
	return pathResult(native.File().Load())
}

func SaveFile(context.Context, *rt.Thread) (rt.Value, error) {
	return pathResult(native.File().Save())
}

func ChooseFolder(context.Context, *rt.Thread) (rt.Value, error) {
	return pathResult(native.Directory().Browse())
}

func messageDialog(message, title rt.Value) (*native.MsgBuilder, error) {
	text, caption := message.String(), title.String()
	if !utf8.ValidString(text) || !utf8.ValidString(caption) || strings.ContainsRune(text, 0) || strings.ContainsRune(caption, 0) {
		return nil, errors.New("dialog: message and title must be valid UTF-8 without NUL characters")
	}
	return native.Message("%s", text).Title(caption), nil
}

func pathResult(path string, err error) (rt.Value, error) {
	if errors.Is(err, native.ErrCancelled) {
		return rt.Str(""), nil
	}
	return rt.Str(path), err
}
