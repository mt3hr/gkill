// Termux のセットアップスクリプト（src/installer/termux/gkill_termux_setup.sh）の静的検査。
//
// スクリプトは main の raw URL から配られ、リリースゲートを通らない。しかも取りに行く zip と
// SHA256SUMS の名前は release 側（package_release.mjs / verify_release_artifacts.mjs）が決める。
// 片方だけ名前を変えると、Termux でだけ「取得できませんでした」になり、ここ以外では誰も気付かない。
import fs from 'node:fs'
import path from 'node:path'
import { spawnSync } from 'node:child_process'
import { fileURLToPath } from 'node:url'
import { binaryZipPlan } from '../package_release.mjs'

const __dirname = path.dirname(fileURLToPath(import.meta.url))
const ROOT = path.resolve(__dirname, '..', '..', '..')
const SCRIPT_REL = 'src/installer/termux/gkill_termux_setup.sh'
const SCRIPT_PATH = path.join(ROOT, ...SCRIPT_REL.split('/'))
const script = fs.readFileSync(SCRIPT_PATH, 'utf8')

// スクリプトの中の「変数="値"」の値を取り出す（1行の代入だけ）
function shellAssignment(name) {
  const m = script.match(new RegExp(`^\\s*${name}="([^"]*)"`, 'm'))
  if (!m) throw new Error(`${name}= の行が無い`)
  return m[1]
}

// スクリプトの ${VAR} を値で置き換える
function expand(template, vars) {
  return template.replace(/\$\{(\w+)\}/g, (_, v) => {
    if (!(v in vars)) throw new Error(`不明な変数 ${v}`)
    return vars[v]
  })
}

function hasBash() {
  return spawnSync('bash', ['--version'], { stdio: 'ignore' }).status === 0
}

describe('Termux のセットアップスクリプト', () => {
  test('取りに行く zip の名前が、release が作る android の zip 2本と一致する', () => {
    const version = '9.8.7'
    const zipTemplate = shellAssignment('ZIP_NAME')
    const arches = [...script.matchAll(/ARCH="(android_\w+)"/g)].map((m) => m[1])
    expect(new Set(arches)).toEqual(new Set(['android_arm64', 'android_arm']))
    const fromScript = [...new Set(arches)].map((arch) => expand(zipTemplate, { ARCH: arch, VERSION: version })).sort()
    const fromRelease = binaryZipPlan(version).filter((p) => p.dir.startsWith('android_')).map((p) => p.zip).sort()
    expect(fromScript).toEqual(fromRelease)
  })

  test('確認に使う SHA256SUMS の名前が、verify_release_artifacts.mjs が書く名前と一致する', () => {
    const sumsTemplate = shellAssignment('SUMS_NAME')
    expect(sumsTemplate).toBe('SHA256SUMS_${VERSION}.txt')
    const writer = fs.readFileSync(path.join(ROOT, 'src', 'tools', 'verify_release_artifacts.mjs'), 'utf8')
    expect(writer).toContain('`SHA256SUMS_${version}.txt`')
  })

  test('ワンライナーの URL がこのファイルの main の raw URL で、README の1行と同じ', () => {
    const url = shellAssignment('GKILL_SETUP_URL')
    expect(url).toBe(`https://raw.githubusercontent.com/mt3hr/gkill/main/${SCRIPT_REL}`)
    const oneLiner = `curl -fsSL ${url} | bash`
    expect(script).toContain(`#   ${oneLiner}`)
    const readme = fs.readFileSync(path.join(ROOT, 'README.md'), 'utf8')
    expect(readme).toContain(oneLiner)
  })

  test('LF だけで書かれ、先頭が bash の shebang', () => {
    const raw = fs.readFileSync(SCRIPT_PATH)
    expect(raw.includes(0x0d)).toBe(false)
    expect(script.startsWith('#!/usr/bin/env bash\n')).toBe(true)
  })

  test('全体を main() に包み、最後の行で呼ぶ（curl | bash で途中のコマンドがスクリプトの続きを読まないように）', () => {
    const lines = script.trimEnd().split('\n')
    expect(lines[lines.length - 1]).toBe('main "$@"')
    // main の外（関数定義の外）で動くのは set と定数の代入だけ
    const topLevel = []
    let depth = 0
    let inHeredoc = null
    for (const line of lines.slice(0, -1)) {
      if (inHeredoc) {
        if (line === inHeredoc) inHeredoc = null
        continue
      }
      const heredoc = line.match(/<<'(\w+)'/)
      if (heredoc) inHeredoc = heredoc[1]
      if (depth === 0 && !/^\s*(#|$)/.test(line) && !/^\w+\(\)\s*\{/.test(line)) topLevel.push(line)
      if (/^\w+\(\)\s*\{/.test(line) && !/\}\s*;?\s*$/.test(line)) depth++
      else if (/^\}\s*$/.test(line)) depth--
    }
    for (const line of topLevel) {
      expect(line, line).toMatch(/^(set -euo pipefail|[A-Z_]+="[^"]*")$/)
    }
  })

  // 画像検索のモデルが前から入っているスマホにだけ、GPU の部品を足す。中身はテスト用の gkill_server で、呼ばれ方だけを見る
  test.skipIf(!hasBash())('更新のとき、GPU の部品は install_tools に任せ、要らないときは呼ばない', () => {
    const functions = script.replace(/main "\$@"\s*$/, '')
    const cases = [
      // [名前, --list の installed, update, 部品がもうあるか, 入れるコマンドの終了コード, 呼ぶか]
      ['モデルが入っていて部品が無い', 1, 0, 0, 0, true],
      ['入れるのに失敗しても続ける', 1, 0, 0, 1, true],
      ['部品がもうある', 1, 0, 1, 0, false],
      ['モデルが古い', 1, 1, 0, 0, false],
      ['モデルが入っていない', 0, 0, 0, 0, false],
    ]
    const input = `${functions}
TEST_MODE=0
root="$(mktemp -d)"
check() {
  PREFIX="$root/$1/usr"; INSTALL_DIR="$root/$1/opt"; GKILL_HOME_DIR="$root/$1/home"
  mkdir -p "$PREFIX/lib" "$INSTALL_DIR"
  if [ "$4" = 1 ]; then touch "$PREFIX/lib/libggml-vulkan.so"; fi
  cat > "$INSTALL_DIR/gkill_server" <<STUB
#!/usr/bin/env bash
case "\\$*" in
  *--list*) echo "tool=semantic_image installed=$2 source=gkill version=1 installable=1 update=$3 download_bytes=0 path=/x" ;;
  *" install_tools semantic_image") echo "CALLED $1"; exit $5 ;;
esac
STUB
  chmod 755 "$INSTALL_DIR/gkill_server"
  add_gpu_part
  echo "FINISHED $1"
}
${cases.map(([, installed, update, backend, exit], n) => `check ${n} ${installed} ${update} ${backend} ${exit}`).join('\n')}
rm -rf "$root"
`
    const res = spawnSync('bash', ['-s'], { input, encoding: 'utf8' })
    expect(res.stderr).toBe('')
    const lines = res.stdout.split('\n')
    cases.forEach(([name, , , , , called], n) => {
      expect(lines.includes(`CALLED ${n}`), name).toBe(called)
      expect(lines.includes(`FINISHED ${n}`), name).toBe(true)
    })
  })

  test.skipIf(!hasBash())('bash -n で構文が通る', () => {
    // パスではなく中身を標準入力で渡す。Windows では PATH の順で bash が WSL のものになることがあり、
    // WSL の bash には C:/… のパスが見えず「No such file or directory」で失敗する（Linux の CI では通る）
    const res = spawnSync('bash', ['-n'], { input: script, encoding: 'utf8' })
    expect(res.stderr).toBe('')
    expect(res.status).toBe(0)
  })
})
