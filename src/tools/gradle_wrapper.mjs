// Gradle ラッパー（gradlew / gradlew.bat）の呼び方。gradle_test.mjs（テスト）と build_mobile.mjs（APK のビルド）が使う。
//
// **ラッパーは必ず絶対パスで呼ぶこと。**
// `gradlew.bat` とパスなしの名前で cmd へ渡すと、`NoDefaultCurrentDirectoryInExePath=1` が
// 設定された環境（Windows のデフォルトではないが、設定している端末はある）ではカレントディレクトリを探さないため
// 「'gradlew.bat' は、内部コマンドまたは外部コマンド… として認識されていません」で失敗する。
// `cwd` を渡していても関係ない（探索順の問題であって、作業ディレクトリの問題ではない）。
// 以前の APK のビルド（package.json の node -e）はパスなしの名前で呼んでいて、呼び出し元のシェルによっては失敗していた。
//
// また `shell: true` は使わない。引数がエスケープされずに連結されるだけで
// （Node が DEP0190 で警告する）、`.\\gradlew.bat` のようなパスは
// バックスラッシュが消えて `.gradlew.bat` になってしまう。
// cmd を明示的に起動して絶対パスを渡すのが一番素直で、エスケープの余地も無い。

import fs from 'node:fs'
import path from 'node:path'
import { spawnSync } from 'node:child_process'

// normalizeGradlewLineEndings は gradlew を LF へ揃えて実行可能にする。
// CRLF で取り込まれていると sh が読めない（.gitattributes で LF 固定にしてあるが、古い checkout への対処）
export function normalizeGradlewLineEndings(projectDir) {
  const wrapper = path.join(projectDir, 'gradlew')
  if (!fs.existsSync(wrapper)) return
  const text = fs.readFileSync(wrapper, 'utf8')
  const lf = text.replace(/\r\n/g, '\n')
  if (lf !== text) fs.writeFileSync(wrapper, lf)
  try {
    fs.chmodSync(wrapper, 0o755)
  } catch {
    // Windows では chmod は効果がないが、gradlew.bat を使うので問題ない
  }
}

// gradlewInvocation は spawnSync に渡す { command, args } を返す（Windows は cmd 経由で gradlew.bat の絶対パス）
export function gradlewInvocation(projectDir, taskArgs, platform = process.platform, env = process.env) {
  if (platform === 'win32') {
    const bat = path.join(projectDir, 'gradlew.bat')
    return { command: env.ComSpec || env.comspec || 'cmd.exe', args: ['/d', '/s', '/c', bat, ...taskArgs], wrapper: bat }
  }
  const wrapper = path.join(projectDir, 'gradlew')
  return { command: wrapper, args: taskArgs, wrapper }
}

// runGradlew は gradlew を実行し、終了コードを返す（起動できなければ投げる）
export function runGradlew(projectDir, taskArgs) {
  normalizeGradlewLineEndings(projectDir)
  const { command, args, wrapper } = gradlewInvocation(projectDir, taskArgs)
  if (!fs.existsSync(wrapper)) {
    throw new Error(`Gradle ラッパーが見つからない: ${wrapper}`)
  }
  const res = spawnSync(command, args, { cwd: projectDir, stdio: 'inherit' })
  if (res.error) {
    throw new Error(`${command} を実行できない: ${res.error.message}`)
  }
  return res.status ?? 1
}
