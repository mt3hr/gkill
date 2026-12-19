#!/usr/bin/env node
// マニュアル生成（resources/manual_src → build/manual）
//
// 共有レイアウト resources/manual_src/_layout.html に各言語×ページのフラグメントを
// 埋め込み、build/manual/{lang}/{page}.html を生成する。
// 本文に載せる画像（resources/manual_images/{lang}/）は build/manual/{lang}/images/ へコピーする。
// 生成ロジックは manual_build.mjs に集約（verify_docs.mjs と共用）。

import fs from 'node:fs'
import path from 'node:path'
import { renderAll, listImageCopies, OUT_DIR } from './manual_build.mjs'

function main() {
  const pages = renderAll()
  for (const { outPath, content } of pages) {
    fs.mkdirSync(path.dirname(outPath), { recursive: true })
    fs.writeFileSync(outPath, content, 'utf8')
  }

  // 画像はコピーし直す前に images/ を空にする（元から消した画像が埋め込みに残らないように）
  const images = listImageCopies()
  if (fs.existsSync(OUT_DIR)) {
    for (const lang of fs.readdirSync(OUT_DIR)) {
      fs.rmSync(path.join(OUT_DIR, lang, 'images'), { recursive: true, force: true })
    }
  }
  for (const { srcPath, outPath } of images) {
    fs.mkdirSync(path.dirname(outPath), { recursive: true })
    fs.copyFileSync(srcPath, outPath)
  }
  console.log(`生成完了: ${pages.length} ページ・画像 ${images.length} 枚 → build/manual/`)
}

main()
