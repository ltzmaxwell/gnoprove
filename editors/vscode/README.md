# gnoprove Editor Integration (`gnoprove -lsp`)

`gnoprove -lsp` runs a zero-dependency JSON-RPC 2.0 Language Server over stdio providing:
- Live `<200ms` diagnostics (`-scan` security/DoS hazards + `// @` contract syntax/refusals)
- Hover documentation on `// @` keywords (`requires`, `ensures`, `invariant`, `rule`, `owns`, `reads`, `nopanic`, `decreases`, `use`, `callerOf`)
- Clickable per-function CodeLenses (`▶ gnoprove verify <Func>`) invoking `gnoprove -func <Func>`

## VS Code

```sh
cd editors/vscode
npm install
# Press F5 in VS Code (Extension Development Host) or package with `npx vsce package`
```

## Neovim (`nvim-lspconfig` / native `vim.lsp.start`)

```lua
vim.api.nvim_create_autocmd("FileType", {
  pattern = "gno",
  callback = function(args)
    vim.lsp.start({
      name = "gnoprove",
      cmd = { "gnoprove", "-lsp" },
      root_dir = vim.fs.root(args.buf, { "gnomod.toml", ".git" }),
    })
  end,
})
```
