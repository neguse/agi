# agi

[herdr-core](https://github.com/herdrdev/herdr-core)（`hc`）の端末で動かす Claude Code のセッションを、選んでまとめて落とし、選んでまとめて起こし直すコマンド。

- `agi down`: 動いているセッションを選び、終わらせる。会話は残る。
- `agi up`: 動いていないセッションを選び、それぞれ新しい hc の端末で再開する。同じ git の worktree（git の外なら同じディレクトリ）で開いた端末があれば、その herdr の space に開く。
  開いた端末は、herdr のアプリが並べ方を書いておく hc の文書（`herdr-app`）に、agi がタブとして足す。デスクトップのアプリが閉じていても、iPhone の herdr に出る。

どちらも fzf に並べ、Tab で印を付け、Enter で決める。
マシンを再起動したあとは `agi up` を、Claude Code を新しい版にしたら `agi down` のあと `agi up` を流す。
見るのは、このマシンの hc の端末で動いている claude だけ。

## 要るもの

- `hc`（herdr-core）
- `fzf`
- Claude Code

## 入れる

[最新の Release](https://github.com/neguse/agi/releases/latest) のバイナリを PATH の通ったところに置く。

```sh
# Linux x86_64。ARM なら agi-linux-arm64、Apple silicon なら agi-darwin-arm64
mkdir -p ~/.local/bin
curl -fsSL -o ~/.local/bin/agi https://github.com/neguse/agi/releases/latest/download/agi-linux-amd64
chmod +x ~/.local/bin/agi
```

```powershell
# Windows x64
Invoke-WebRequest -OutFile agi.exe https://github.com/neguse/agi/releases/latest/download/agi-windows-amd64.exe
```

Go があれば、`go install github.com/neguse/agi@latest` でも作れる。
