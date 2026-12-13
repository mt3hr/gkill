// 撮るときに入力する例（言語ごと）。マニュアル本文の例と同じ文字にする（変えたら各言語のページも直す）。
//   KFTL_EXAMPLE    … kftl-syntax.html の「まずはこの例から」の例（1要素が1行）。日本語以外は ASCII の記号（# , /expense /mood）で書く
//   TIMEIS_TITLES   … playing.html の画像で始めておく打刻のタイトル
//   DNOTE_ITEM_TITLE … dnote.html の「集計を作りたい（例: 支出の合計）」で入れるタイトル
// 記録の中身（サンプルデータ）は日本語だけなので、サンプルデータを検索する語（rykv.mjs の「駅」など）は言語によらず日本語のまま。

export const EXAMPLES = {
  ja: {
    KFTL_EXAMPLE: ['駅前のパン屋に寄った', '。散歩', '、', 'ーん', 'パン屋', 'クロワッサン', '-200', '、', 'ーら', '8'],
    TIMEIS_TITLES: ['読書', '洗濯'],
    DNOTE_ITEM_TITLE: '支出の合計',
  },
  en: {
    KFTL_EXAMPLE: ['Stopped by the bakery near the station', '#walk', ',', '/expense', 'Bakery', 'Croissant', '-200', ',', '/mood', '8'],
    TIMEIS_TITLES: ['Reading', 'Laundry'],
    DNOTE_ITEM_TITLE: 'Total spending',
  },
  zh: {
    KFTL_EXAMPLE: ['顺路去了车站前的面包店', '#散步', ',', '/expense', '面包店', '可颂', '-200', ',', '/mood', '8'],
    TIMEIS_TITLES: ['读书', '洗衣服'],
    DNOTE_ITEM_TITLE: '支出合计',
  },
  ko: {
    KFTL_EXAMPLE: ['역 앞 빵집에 들렀다', '#산책', ',', '/expense', '빵집', '크루아상', '-200', ',', '/mood', '8'],
    TIMEIS_TITLES: ['독서', '빨래'],
    DNOTE_ITEM_TITLE: '지출 합계',
  },
  es: {
    KFTL_EXAMPLE: ['Pasé por la panadería de la estación', '#paseo', ',', '/expense', 'Panadería', 'Cruasán', '-200', ',', '/mood', '8'],
    TIMEIS_TITLES: ['Lectura', 'Colada'],
    DNOTE_ITEM_TITLE: 'Gasto total',
  },
  fr: {
    KFTL_EXAMPLE: ['Passé à la boulangerie de la gare', '#promenade', ',', '/expense', 'Boulangerie', 'Croissant', '-200', ',', '/mood', '8'],
    TIMEIS_TITLES: ['Lecture', 'Lessive'],
    DNOTE_ITEM_TITLE: 'Total des dépenses',
  },
  de: {
    KFTL_EXAMPLE: ['Beim Bäcker am Bahnhof vorbeigeschaut', '#Spaziergang', ',', '/expense', 'Bäckerei', 'Croissant', '-200', ',', '/mood', '8'],
    TIMEIS_TITLES: ['Lesen', 'Wäsche'],
    DNOTE_ITEM_TITLE: 'Ausgaben gesamt',
  },
}

// lang の例を返す。無ければ投げる（言語を足したらここにも足す）
export function examplesFor(lang) {
  const e = EXAMPLES[lang]
  if (!e) throw new Error(`撮影の例が無い言語: ${lang}（scenes/examples.mjs に足す）`)
  return e
}
