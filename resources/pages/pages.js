// 入口ページと読みもの2ページの言語を切り替え、入口ページの動画を再生する。
// 本文の日本語は HTML にある。ほかの言語は texts/〈言語〉.json を読み、data-t の付いた要素の中身と data-alt の付いた画像の説明を置き換える。
// 置き換える文は自分たちで書いた JSON だけで、<kbd> や <br> を含むので innerHTML で入れる。
{
  const LANGS = ['ja', 'en', 'zh', 'ko', 'es', 'fr', 'de']
  const asked = new URLSearchParams(location.search).get('lang')
  const wanted = [asked, ...navigator.languages].filter(Boolean).map((l) => l.slice(0, 2).toLowerCase())
  // 7言語のどれでもないときは英語にする
  const lang = wanted.find((l) => LANGS.includes(l)) ?? 'en'
  const root = document.documentElement

  const apply = (texts) => {
    const t = { ...texts.common, ...texts[root.dataset.page] }
    root.lang = lang
    document.title = t.title
    document.querySelector('meta[name=description]').content = t.description
    // 文が無いキーは日本語のまま残す
    for (const el of document.querySelectorAll('[data-t]')) el.innerHTML = t[el.dataset.t] ?? el.innerHTML
    for (const el of document.querySelectorAll('[data-alt]')) el.alt = t[el.dataset.alt] ?? el.alt
    for (const el of document.querySelectorAll('a[href^="manual/ja/"]')) el.setAttribute('href', el.getAttribute('href').replace('/ja/', `/${lang}/`))
    // 動画は日本語版と英語版だけ。日本語のほかは英語版を見せる
    for (const el of document.querySelectorAll('[data-videos]')) el.hidden = el.dataset.videos === 'ja'
    for (const el of document.querySelectorAll('.langs a')) {
      if (el.lang === lang) el.setAttribute('aria-current', 'true')
      else el.removeAttribute('aria-current')
    }
  }

  // 選んだ言語を、次に開くページへ引き継ぐ
  const keepLang = () => {
    if (asked === null) return
    for (const el of document.querySelectorAll('a[href]')) {
      const [, page, hash] = el.getAttribute('href').match(/^((?:index|story|why)\.html)(#.*)?$/) ?? []
      if (page) el.setAttribute('href', `${page}?lang=${lang}${hash ?? ''}`)
    }
  }

  // 動画は、押したときに初めて読み込んでその場で再生する（開いただけでは YouTube と通信しない）
  const playVideo = (event) => {
    const link = event.target.closest('.videos a')
    // 新しいタブで開く操作は、ふつうのリンクのまま
    if (!link || event.ctrlKey || event.metaKey || event.shiftKey) return
    event.preventDefault()
    const youtubeId = new URL(link.href).searchParams.get('v')
    const player = document.createElement(youtubeId ? 'iframe' : 'video')
    if (youtubeId) {
      player.title = link.querySelector('h3').textContent
      player.allow = 'autoplay; encrypted-media; fullscreen; picture-in-picture'
      // 埋め込み元を伝えないと、YouTube が再生を断ることがある
      player.referrerPolicy = 'strict-origin-when-cross-origin'
      player.src = `https://www.youtube-nocookie.com/embed/${youtubeId}?autoplay=1&rel=0`
    } else {
      player.controls = true
      player.autoplay = true
      player.setAttribute('aria-label', link.querySelector('h3').textContent)
      player.src = link.href
    }
    link.replaceWith(player)
    player.focus()
  }
  document.addEventListener('click', playVideo)

  const ready = new Promise((resolve) => document.addEventListener('DOMContentLoaded', resolve))
  if (lang === 'ja') {
    ready.then(keepLang)
  } else {
    // 日本語が一瞬見えないように、置き換えるまで隠す。読めなければ日本語のまま出す
    root.style.visibility = 'hidden'
    const texts = fetch(`texts/${lang}.json`).then((r) => {
      if (!r.ok) throw new Error(`texts/${lang}.json: ${r.status}`)
      return r.json()
    })
    Promise.all([texts, ready])
      .then(([t]) => apply(t))
      .catch((e) => console.error(e))
      .finally(async () => {
        await ready
        keepLang()
        root.style.visibility = ''
      })
  }
}
