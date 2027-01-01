package runtime

import (
	"encoding/json"
	"os"
	"syscall/js"
)

const saveKeyPrefix = "scratch-go:save:"

func init() {
	browserReadSave = readLocalSave
	browserWriteSave = writeLocalSave
}

func localSaveStorage() js.Value {
	global := js.Global()
	return global.Get("Reflect").Call("get", global, "localStorage")
}

func readLocalSave(id string) (text string, err error) {
	defer func() {
		if recover() != nil {
			text, err = "", errSaveStorage
		}
	}()
	storage := localSaveStorage()
	if storage.Type() != js.TypeObject {
		return "", errSaveStorage
	}
	value := storage.Call("getItem", saveKeyPrefix+id)
	if value.IsNull() {
		return "", os.ErrNotExist
	}
	if value.Type() != js.TypeString {
		return "", errSaveRead
	}
	global := js.Global()
	if global.Get("Object").Invoke(value).Get("length").Float() > maxSaveBytes {
		return "", errSaveSize
	}
	wellFormed := global.Get("String").Get("prototype").Get("isWellFormed")
	if wellFormed.Type() == js.TypeFunction && !wellFormed.Call("call", value).Bool() {
		return "", errSaveText
	}
	return value.String(), nil
}

func writeLocalSave(id, text string) (err error) {
	defer func() {
		if recover() != nil {
			err = errSaveStorage
		}
	}()
	storage := localSaveStorage()
	if storage.Type() != js.TypeObject {
		return errSaveStorage
	}
	encoded, err := json.Marshal(text)
	if err != nil {
		return errSaveText
	}
	value := js.Global().Get("JSON").Call("parse", string(encoded))
	storage.Call("setItem", saveKeyPrefix+id, value)
	return nil
}
