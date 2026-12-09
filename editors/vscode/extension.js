const vscode = require("vscode");
const { LanguageClient, TransportKind } = require("vscode-languageclient/node");

let client;

function activate(context) {
  const cfg = vscode.workspace.getConfiguration("gnoprove");
  const bin = cfg.get("binary", "gnoprove");

  const serverOptions = {
    command: bin,
    args: ["-lsp"],
    transport: TransportKind.stdio,
  };
  const clientOptions = {
    documentSelector: [{ scheme: "file", language: "gno" }],
  };

  client = new LanguageClient("gnoprove", "gnoprove LSP", serverOptions, clientOptions);
  client.start();

  const out = vscode.window.createOutputChannel("gnoprove");
  const cmd = vscode.commands.registerCommand("gnoprove.verifyFunc", (filePath, fnName) => {
    const warm = vscode.workspace.getConfiguration("gnoprove").get("warm", true) ? " -warm" : "";
    const term = vscode.window.createTerminal("gnoprove");
    term.show(true);
    term.sendText(`${bin} -verify -vacuity -auto-fold -counterexample${warm} -func ${fnName} "${filePath}"`);
    out.appendLine(`Verifying ${fnName} in ${filePath}...`);
  });

  context.subscriptions.push(cmd, out);
}

function deactivate() {
  return client ? client.stop() : undefined;
}

module.exports = { activate, deactivate };
