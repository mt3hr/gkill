// CodeQL のローカル実行（codeql.mjs）の、結果の読み取りと「既知の指摘」との比較のテスト。
//
// ここが違うと、新しい指摘が出ているのに成功で終わるか、1言語だけ記録し直したときに
// 実行していない言語の記録が消えて、次に全言語で実行したとき一斉に失敗する。
import { compareWithBaseline, mergeBaseline, parseArgs, parseSarif } from '../codeql.mjs'

function finding(fingerprint, lang, extra = {}) {
  return { fingerprint, lang, rule: `${lang}/rule`, file: 'src/a', message: '説明', ...extra }
}

describe('parseArgs', () => {
  test('言語の指定がなければ Gradle の要らない2言語、--all なら全部、指定があればそれだけ', () => {
    expect(parseArgs([]).languages).toEqual(['go', 'javascript-typescript'])
    expect(parseArgs(['--all']).languages).toEqual(['go', 'javascript-typescript', 'java-kotlin'])
    const one = parseArgs(['go', '--update-baseline'])
    expect(one.languages).toEqual(['go'])
    expect([...one.flags]).toEqual(['--update-baseline'])
  })

  test('未対応のオプションと言語は、実行せずに理由を返す', () => {
    expect(parseArgs(['--update']).error).toContain('--update')
    expect(parseArgs(['python']).error).toContain('python')
    expect(parseArgs(['toString']).error).toContain('toString')
  })
})

describe('parseSarif', () => {
  const result = {
    ruleId: 'go/example',
    rule: { index: 0 },
    message: { text: '1行目\n2行目' },
    partialFingerprints: { primaryLocationLineHash: 'hash1' },
    locations: [{ physicalLocation: { artifactLocation: { uri: 'src/a.go' }, region: { startLine: 10 } } }],
  }
  const sarif = (...results) => ({
    runs: [{ tool: { driver: { rules: [{ id: 'go/example', properties: { 'problem.severity': 'warning' } }] } }, results }],
  })

  test('規則・場所・重さ・説明の1行目を取り出す', () => {
    expect(parseSarif(sarif(result), 'go')).toEqual([{
      fingerprint: 'go/example|src/a.go|hash1',
      lang: 'go',
      rule: 'go/example',
      severity: 'warning',
      file: 'src/a.go',
      line: 10,
      message: '1行目',
    }])
  })

  test('行がずれただけなら同じ指摘として扱う。ハッシュが無いときだけ行番号で見分ける', () => {
    const at_line = (line, fingerprints) => ({
      ...result,
      partialFingerprints: fingerprints,
      locations: [{ physicalLocation: { artifactLocation: { uri: 'src/a.go' }, region: { startLine: line } } }],
    })
    const with_hash = parseSarif(sarif(at_line(10, { primaryLocationLineHash: 'hash1' }), at_line(20, { primaryLocationLineHash: 'hash1' })), 'go')
    expect(with_hash[0].fingerprint).toBe(with_hash[1].fingerprint)
    const without_hash = parseSarif(sarif(at_line(10), at_line(20)), 'go')
    expect(without_hash.map((f) => f.fingerprint)).toEqual(['go/example|src/a.go|L10', 'go/example|src/a.go|L20'])
  })

  test('場所や規則の情報が欠けていても、指摘を捨てない', () => {
    expect(parseSarif({ runs: [{ results: [{}] }] }, 'go')).toEqual([{
      fingerprint: '(unknown rule)|(no location)|L0',
      lang: 'go',
      rule: '(unknown rule)',
      severity: 'unknown',
      file: '(no location)',
      line: 0,
      message: '',
    }])
    expect(parseSarif({}, 'go')).toEqual([])
  })
})

describe('mergeBaseline', () => {
  const previous = [finding('old-go', 'go'), finding('old-js', 'javascript-typescript'), finding('old-none', undefined)]

  test('一部の言語だけを実行したら、その言語ぶんだけを差し替える', () => {
    const merged = mergeBaseline(previous, [finding('new-go', 'go')], ['go'])
    expect(merged.map((f) => f.fingerprint)).toEqual(['new-go', 'old-js', 'old-none'])
  })

  test('実行した言語の指摘が0件になったら、その言語の記録を消す', () => {
    expect(mergeBaseline(previous, [], ['go']).map((f) => f.fingerprint)).toEqual(['old-js', 'old-none'])
  })

  test('全言語を実行したら作り直す', () => {
    const merged = mergeBaseline(previous, [finding('new-go', 'go')], ['go', 'javascript-typescript', 'java-kotlin'])
    expect(merged.map((f) => f.fingerprint)).toEqual(['new-go'])
  })

  test('並びは指標順で、行番号のように動く値は記録しない', () => {
    const merged = mergeBaseline([], [finding('b', 'go', { line: 10, severity: 'warning' }), finding('a', 'go')], ['go'])
    expect(merged.map((f) => f.fingerprint)).toEqual(['a', 'b'])
    expect(Object.keys(merged[1])).toEqual(['fingerprint', 'lang', 'rule', 'file', 'message'])
  })
})

describe('compareWithBaseline', () => {
  const baseline = [finding('known', 'go'), finding('fixed', 'go'), finding('other', 'javascript-typescript')]

  test('記録に無い指摘と、出なくなった指摘を分ける。実行していない言語の記録は「出なくなった」に数えない', () => {
    const { fresh, gone } = compareWithBaseline([finding('known', 'go'), finding('new', 'go')], baseline, ['go'])
    expect(fresh.map((f) => f.fingerprint)).toEqual(['new'])
    expect(gone.map((f) => f.fingerprint)).toEqual(['fixed'])
  })

  test('記録が空なら、出た指摘は全部新しい', () => {
    expect(compareWithBaseline([finding('new', 'go')], [], ['go']).fresh).toHaveLength(1)
  })
})
