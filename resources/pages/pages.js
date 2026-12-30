// 入口ページの動画の再生と、日本語のページを開いた人への、ほかの言語のページの案内。
// 言語ごとのページは組み立てるときに作る（src/tools/pages/）。ここでは文章を差し替えない。
{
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

  // 日本語のページを日本語以外のブラウザで開いた人に、その人の言語のページを案内する。
  // 自動では移さない（検索エンジンが日本語のページを読めなくなり、日本語で読みたい人も戻れなくなる）
  const GUIDES = {
    en: 'View this page in English',
    zh: '查看中文页面',
    ko: '한국어로 보기',
    es: 'Ver esta página en español',
    fr: 'Voir cette page en français',
    de: 'Diese Seite auf Deutsch ansehen',
  }
  const showGuide = () => {
    if (document.documentElement.lang !== 'ja') return
    const wanted = navigator.languages.map((l) => l.slice(0, 2).toLowerCase())
    // 7言語のどれでもないときは英語にする
    const lang = wanted.find((l) => l === 'ja' || Object.hasOwn(GUIDES, l)) ?? 'en'
    if (lang === 'ja') return
    const guide = document.createElement('a')
    guide.className = 'guide'
    guide.lang = lang
    guide.hreflang = lang
    guide.href = document.querySelector(`.langs a[lang="${lang}"]`).href
    guide.textContent = GUIDES[lang]
    document.querySelector('header').prepend(guide)
  }
  document.addEventListener('DOMContentLoaded', showGuide)
}
