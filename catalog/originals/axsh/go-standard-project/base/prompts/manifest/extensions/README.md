# 拡張マニフェスト

このディレクトリの直下では、フォルダだけを拡張アプリとして読みます。
`README.md` などのファイルは読み飛ばし、配布しません。

アプリのマニフェストは `extensions/{app-name}/` に置きます。
`app-name` は `^[a-z0-9]+(-[a-z0-9]+)*$` に一致するディレクトリ名です。
Windows の予約名は使えません。

各アプリディレクトリは `policies`、`procedures`、`capabilities`、`refs` だけを持ちます。
アプリディレクトリ直下の余分なファイルはコンパイルエラーになります。

配布名は `{id}.{app-name}` です。
例: `extensions/billing/capabilities/example.md` はスキル `example.billing` として配布します。
