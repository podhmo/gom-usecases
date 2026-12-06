# goparser: Devin session分析の定型化

2026-12-06

## 目的

`2026-12-06-goparser-devin-session-analysis.md` で行ったDevin session履歴分析を、次回も同じ入力から同じ集計へ辿れるように定型化する。目的はAIに考察させること自体ではなく、raw export、normalized events、集計表、最終memoの境界を決めて再現性を上げることである。

これはgoparser core logicではなくprocess toolingである。

## 入力と出力

### 入力

必須:

1. 分析対象のDevin session IDまたはsession URLのリスト
2. 各sessionへアクセスできるDevin session。exportはbuiltin `devin_session_events` toolを使う

optional:

1. PR番号、theme、session IDを対応付けるmetadata JSON
2. 分析対象外にするevent typeや時刻。今回のCLIにはまだfilterを入れていない

metadata例:

```json
[
  {
    "session": "f5a4f44ccf5d44089586a100114516d1",
    "pr": "#29",
    "theme": "parser-internal tree/witness modernization"
  }
]
```

### 中間出力

再現のため、次の順でartifactを作る。

1. raw detail export: `.tmp-session-analysis/raw/<session>/<offset>.txt`
2. normalized compact events: `.tmp-session-analysis/events.jsonl`
3. machine aggregate: `.tmp-session-analysis/summary.md` / `summary.json`
4. 人間の解釈を書く最終memo: `docs/sketch/ja/...md`

raw exportにはuser messageやcommand outputの一部が残る。secretやprivate codeを含みうるので、そのままpublic repoへcommitしない。commitするのは集計と解釈を書いたmemoを基本とし、raw artifactを残す場合はredactionを確認する。

## なぜstandalone API clientにしないか

今回は `DEVIN_API_TOKEN` などのsecretを前提にしない。分析を実行するDevin session自体が `devin_session_events` toolを持っているので、exportだけはそのbuiltin toolを使う。一方、集計はrepo内のGo CLIに寄せ、`go test ./...` で検証できるようにした。

この分業には限界がある。`devin_session_events` の `details` は人間向けformatted textを返すため、CLIはそのformatから埋め込まれたJSONをparseする。 stableなmachine export APIではないので、format変更には弱い。これはDevin側にmachine-readableなsession event export APIがあれば解消する種類の不足である。

## export手順

`scripted_tools` で次を実行する。`tools` は `scripted_tools` 実行環境だけに存在するので、普通のPython scriptとしては実行しない。

```python
import pathlib, shutil

session_ids = [
    "SESSION_ID_OR_UUID",
]
root = pathlib.Path("/home/ubuntu/repos/gom-usecases/.tmp-session-analysis/raw")

for sid in session_ids:
    sid = sid.removeprefix("devin-")
    if "/" in sid:  # session URLが渡された場合は最後のpath要素を使う
        sid = sid.rstrip("/").rsplit("/", 1)[-1].removeprefix("devin-")
    out = root / sid
    if out.exists():
        shutil.rmtree(out)
    out.mkdir(parents=True)

    offset = 0
    total = 0
    while True:
        text = await tools.devin_session_events(
            action="details",
            session_id=sid,
            offset=offset,
            limit=50,
            max_content_length=1000,
        )
        (out / f"{offset:06d}.txt").write_text(text)
        count = text.count("\n--- event-")
        total += count
        if count < 50:
            break
        offset += 50
        if offset >= 10000:
            raise RuntimeError(f"too many events in {sid}")
    print("exported", sid, total, "events")
```

`max_content_length=1000` は意図的である。100だと長いshell commandまで截断され、command repetitionやfailure分析が壊れる。1000でも長いmessage/outputは截断されるが、集計に必要な `command`、`process_id`、`exit_code`、`file_path` は通常残る。

## 集計手順

repo rootではなく `goparser/` から実行する。

```sh
cd /home/ubuntu/repos/gom-usecases/goparser
go run ./cmd/goparser-session-analysis parse \
  -raw ../.tmp-session-analysis/raw \
  -out ../.tmp-session-analysis/events.jsonl
go run ./cmd/goparser-session-analysis summarize \
  -events ../.tmp-session-analysis/events.jsonl \
  -meta ../.tmp-session-analysis/sessions.json \
  > ../.tmp-session-analysis/summary.md
go run ./cmd/goparser-session-analysis summarize \
  -events ../.tmp-session-analysis/events.jsonl \
  -meta ../.tmp-session-analysis/sessions.json \
  -format json \
  > ../.tmp-session-analysis/summary.json
```

`parse` はraw detail textからevent headerとembedded JSONを抜き、compactなJSONLへ変換する。message本文、shell output、file contents keyのような大きなfieldはnormalized eventsへ残さない。raw detail exportの方を参照する。

`summarize` は次を出す。

- sessionごとのevent数、shell command数、shell秒数、失敗command数、full check回数、file open/edit数、message数
- literalに同一なrepeated command
- 失敗command
- file hotspot

DuckDBは必須にしない。今回の集計はGo stdlibだけで足り、`go test ./...` に乗る方がrepo運用と合う。normalized `events.jsonl` を残すので、必要ならDuckDBやpandasへ読み直せる。

## 検証

このsession自身の1820 eventsをexportしてparse/summarizeした。CLIは1719 events時点でもpanicなくparseでき、shell command 83件、file open/edit、失敗command、full check回数をmarkdown表へ出力できた。その後の再exportでは1820 events、shell command 85件、full check 3件となった。unit testとしてはshell start/completion pairing、compact化、file hotspot、markdown出力を `main_test.go` で確認している。

検証中に分かった制約:

- `max_content_length=100` では長いcommand自体が截断されるため、失敗command表が不正確になる。1000を使う
- repeated commandは文字列完全一致なので、`sh scripts/check-goparser.sh` と `sh scripts/check-goparser.sh > log 2>&1` は別commandになる
- shell秒数はprocess時間であり、agentが考えていた時間やtool outputを読んだ時間ではない
- shell startに対応するcompletionがない進行中processはまだ集計していない

## 今後の改善候補

1. stableなmachine-readable export APIがあるなら、formatted text parserをやめる
2. session URL/PR URL listからsession IDを抽出する前段を用意する
3. 分析を実行しているsession自身のeventをmetadataや時刻で除外する
4. incomplete shell command、tool別event数、compiler diagnostic利用数を集計へ足す
5. raw artifactのredaction policyを決める

現時点ではprototypeなので、`goparser/README.md` や `.devin/skills/goparser-dev` への組み込みはしていない。次回実際に複数sessionを分析して出力が十分だったら、運用documentへ昇格する。

最終確認としてrepo rootで `sh scripts/check-goparser.sh` を実行した。upstream compiler commitは `15957dda784860a1f712d38cbc0359da10bff123`、runtime pseudo-versionは `v0.0.0-20261205210035-15957dda7848` で、`gom test` は836 run / 0 failed / 1 skipped / warnings 0、`go test ./...` はpassedだった。scriptによるworking tree差分はなかった。
