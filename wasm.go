package main

import (
	"encoding/base64"
	"errors"
	"html"
	"io"
	"os"
	"path/filepath"
)

func wasmPageStart(title string) string {
	if title == "" {
		title = "Scratch project"
	}
	return `<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<link rel="icon" href="data:,">
<title>` + html.EscapeString(title) + `</title>
<style>
html, body { width: 100%; height: 100%; margin: 0; overflow: hidden; background: black; color: white; }
canvas { display: block; }
#status, noscript { position: fixed; top: 1rem; left: 1rem; right: 1rem; z-index: 1; font: 1rem system-ui, sans-serif; overflow-wrap: anywhere; }
</style>
</head>
<body>
<p id="status" role="status">Loading Scratch project...</p>
<noscript>Enable JavaScript to run this Scratch project.</noscript>
<script>
const statusElement = document.getElementById("status");
function showFailure(error) {
  statusElement.hidden = false;
  statusElement.textContent = "Scratch project failed: " + (error?.message || String(error));
}
window.addEventListener("error", event => showFailure(event.error || event.message));
window.addEventListener("unhandledrejection", event => showFailure(event.reason));
</script>
`
}

const wasmRunStart = `</script>
<script>
(async () => {
  if (location.protocol === "file:" && globalThis.AudioContext?.prototype.createScriptProcessor) {
    globalThis.AudioContext = class extends AudioContext {
      get audioWorklet() { return undefined; }
    };
  }
  const runtime = new Go();
  const makeCallback = runtime._makeFuncWrapper.bind(runtime);
  runtime._makeFuncWrapper = id => {
    const callback = makeCallback(id);
    return function(...args) {
      if (!runtime.exited) return callback.apply(this, args);
    };
  };
  runtime.exit = code => {
    for (const timer of runtime._scheduledTimeouts.values()) clearTimeout(timer);
    runtime._scheduledTimeouts.clear();
    document.querySelector("canvas")?.remove();
    if (code !== 0) {
      showFailure("exit status " + code);
    } else {
      statusElement.textContent = "Project closed. Reload to restart.";
      statusElement.hidden = false;
    }
  };
`

const wasmLoadEmbedded = `  const data = document.getElementById("project-wasm");
  const encoded = data.textContent;
  data.remove();
  let bytes;
  if (typeof Uint8Array.fromBase64 === "function") {
    bytes = Uint8Array.fromBase64(encoded);
  } else {
    const binary = atob(encoded);
    bytes = new Uint8Array(binary.length);
    for (let index = 0; index < binary.length; index++) bytes[index] = binary.charCodeAt(index);
  }
  const { instance } = await WebAssembly.instantiate(bytes, runtime.importObject);
`

const wasmLoadSite = `  const response = await fetch("./main.wasm");
  if (!response.ok) throw new Error("main.wasm: HTTP " + response.status);
  const type = (response.headers.get("Content-Type") || "").split(";")[0].trim().toLowerCase();
  const { instance } = type === "application/wasm" && WebAssembly.instantiateStreaming
    ? await WebAssembly.instantiateStreaming(response, runtime.importObject)
    : await WebAssembly.instantiate(await response.arrayBuffer(), runtime.importObject);
`

const wasmRunEnd = `  statusElement.hidden = true;
  await runtime.run(instance);
})().catch(showFailure);
</script>
</body>
</html>
`

func writeWasmHTML(output, binary, goRoot, title string) error {
	return writeNew(output, 0644, func(destination io.Writer) error {
		if _, err := io.WriteString(destination, wasmPageStart(title)+"<!--\n"); err != nil {
			return err
		}
		if err := copyFile(destination, filepath.Join(goRoot, "LICENSE")); err != nil {
			return err
		}
		if _, err := io.WriteString(destination, "\n-->\n<script>\n"); err != nil {
			return err
		}
		if err := copyFile(destination, filepath.Join(goRoot, "lib", "wasm", "wasm_exec.js")); err != nil {
			return err
		}
		if _, err := io.WriteString(destination, "\n</script>\n<script id=\"project-wasm\" type=\"application/wasm\">"); err != nil {
			return err
		}
		encoded := base64.NewEncoder(base64.StdEncoding, destination)
		if err := errors.Join(copyFile(encoded, binary), encoded.Close()); err != nil {
			return err
		}
		_, err := io.WriteString(destination, wasmRunStart+wasmLoadEmbedded+wasmRunEnd)
		return err
	})
}

func writeWasmSite(output, binary, goRoot, title string) (err error) {
	output = filepath.Clean(output)
	if err := os.MkdirAll(filepath.Dir(output), 0755); err != nil {
		return err
	}
	if err := os.Mkdir(output, 0755); err != nil {
		return err
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, os.RemoveAll(output))
		}
	}()
	if err := copyNew(filepath.Join(output, "main.wasm"), binary, 0644); err != nil {
		return err
	}
	if err := copyNew(filepath.Join(output, "wasm_exec.js"), filepath.Join(goRoot, "lib", "wasm", "wasm_exec.js"), 0644); err != nil {
		return err
	}
	if err := copyNew(filepath.Join(output, "LICENSE"), filepath.Join(goRoot, "LICENSE"), 0644); err != nil {
		return err
	}
	page := wasmPageStart(title) + `<script src="./wasm_exec.js">` + wasmRunStart + wasmLoadSite + wasmRunEnd
	return writeBytes(filepath.Join(output, "index.html"), []byte(page))
}

func copyNew(output, source string, mode os.FileMode) error {
	return writeNew(output, mode, func(destination io.Writer) error {
		return copyFile(destination, source)
	})
}

func copyFile(destination io.Writer, path string) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	_, err = io.Copy(destination, file)
	return err
}
