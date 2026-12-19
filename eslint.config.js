import pluginVue from 'eslint-plugin-vue'
import vueTsEslintConfig from '@vue/eslint-config-typescript'
import pluginPlaywright from 'eslint-plugin-playwright'

export default [
  {
    name: 'app/files-to-lint',
    files: ['**/*.{ts,mts,tsx,vue,js,mjs}'],
  },
  {
    name: 'app/files-to-ignore',
    ignores: ['build/**', 'release/**', '**/coverage/**', 'src/server/**'],
  },
  ...pluginVue.configs['flat/essential'],
  ...vueTsEslintConfig(),
  {
    rules: {
      '@typescript-eslint/no-unused-vars': [
        'warn',
        {
          argsIgnorePattern: '^_',
          varsIgnorePattern: '^_',
          caughtErrorsIgnorePattern: '^_',
          destructuredArrayIgnorePattern: '^_',
        },
      ],
      '@typescript-eslint/no-explicit-any': 'error',
      '@typescript-eslint/no-empty-object-type': 'error',
      // v-html は利用者由来テキストのstored XSS経路になりうる。正当な使用は
      // DOMPurify でサニタイズ済みの idf-kyou-view.vue の1箇所だけで、そこには
      // 個別の disable コメントが付いている。新たな v-html はビルドで止める。
      'vue/no-v-html': 'error',
    },
  },
  {
    // ログの深刻度の使い分けを自動チェックで守る。src/client には console.log / console.info が
    // 1件も無く、エラーは console.error、想定内の機能低下は console.warn、開発用の
    // 詳細は console.debug という使い分けになっている。規約がどこにも無いので
    // 慣習だけで保たれていて、次に足した1行で崩れうる。allow に入っていない console.log は
    // 「消し忘れた print デバッグ」なので、CI で止める。
    // 対象は src/client 本体のみ（__tests__ と src/tools は CLI 出力として log を使う）。
    name: 'app/no-console-log',
    files: ['src/client/**/*.{ts,mts,tsx,vue}'],
    ignores: ['src/client/__tests__/**'],
    rules: {
      'no-console': ['error', { allow: ['warn', 'error', 'debug'] }],
    },
  },
  {
    // AGENTS.md「Naming convention (identifiers)」の自動チェック。
    // 対象は src/client 本体のみ:
    //  - .js/.mjs に適用するとルールがパーササービス要求でクラッシュするため files 必須
    //  - __tests__ は camelCase を使うので対象外
    //  - *.d.ts は外部API(CookieStore等)のミラーなので対象外
    name: 'app/naming-convention',
    files: ['src/client/**/*.{ts,mts,tsx,vue}'],
    ignores: ['src/client/__tests__/**', '**/*.d.ts'],
    rules: {
      '@typescript-eslint/naming-convention': [
        'error',
        // (1) import 名は外部モジュール由来なので対象外
        { selector: 'import', format: null },
        // (2) 型・クラス・interface・typeAlias・enum名・型パラメータ = PascalCase
        { selector: 'typeLike', format: ['PascalCase'] },
        // (3) enumメンバー = snake_case(GkillErrorCodes 等の実態)
        { selector: 'enumMember', format: ['snake_case'] },
        // (4) コンポーザブル useXxx / イベントコールバック onXxx = camelCase
        //     ^use|on の直後が大文字のときだけ適用。use_reps 等の snake はデフォルトの規則が適用される
        {
          selector: ['variable', 'function', 'parameter', 'classProperty', 'classMethod'],
          filter: { regex: '^(use|on)[A-Z0-9]', match: true },
          format: ['camelCase'],
        },
        // (5) CRUDリレーハンドラをまとめたもの xxxHandlers = camelCase
        {
          selector: ['variable', 'parameter', 'classProperty'],
          filter: { regex: '[a-z0-9]Handlers$', match: true },
          format: ['camelCase'],
        },
        // (6) オブジェクトリテラルキー・型プロパティは対象外
        //     (mermaid/DOMPurify/GoogleMaps 等の外部APIキーと useFloatingDialog
        //      オプションが大半のため)
        {
          selector: ['objectLiteralProperty', 'objectLiteralMethod', 'typeProperty', 'typeMethod'],
          format: null,
        },
        // (7) 分割代入は元の名前をコピーするだけなので対象外
        { selector: 'variable', modifiers: ['destructured'], format: null },
        // (8) on_xxx(snake)は禁止 → onXxx(camelCase)に統一する
        {
          selector: ['variable', 'function', 'parameter', 'classProperty', 'classMethod'],
          filter: { regex: '^on_', match: true },
          format: null,
          custom: { regex: '^on_', match: false },
        },
        // (9) モジュールトップレベル const は UPPER_CASE も許容(kftl-prefixes.ts 等)
        {
          selector: 'variable',
          modifiers: ['const', 'global'],
          format: ['snake_case', 'UPPER_CASE'],
          leadingUnderscore: 'allow',
        },
        // (10) デフォルト: snake_case(データクラスのプロパティ/メソッド・ローカル変数・通常関数)
        {
          selector: 'default',
          format: ['snake_case'],
          leadingUnderscore: 'allow',
          trailingUnderscore: 'allow',
        },
      ],
    },
  },
  {
    // E2Eテストで「気づかないうちに成功するテスト」が再発しないようにする。
    //
    // no-conditional-in-test:
    //   `if (await x.count() > 0) { ...本体... }` のように条件で包むと、
    //   要素が見つからないときに何も検証せずパスしてしまう。
    //   対象が見つかることを前提にする（見つからなければ失敗する）書き方にする。
    //   待ってから要素を取得したい場合は crud-helpers の waitForKyouByText 等を使う。
    //
    // no-wait-for-timeout:
    //   固定時間のsleepは遅いマシンで足りずに不安定になり、
    //   速いマシンでは無駄に待つ。expect(...).toBeVisible() 等の
    //   自動リトライする待機に置き換える。
    //
    // no-skipped-test は無効のまま。
    //   `test.skip(!alive, 'gkill server is not running')` は
    //   サーバ未起動時に飛ばすための正当な使い方。
    name: 'e2e/playwright',
    files: ['src/client/__tests__/e2e/**/*.ts'],
    plugins: { playwright: pluginPlaywright },
    rules: {
      'playwright/no-conditional-in-test': 'error',
      'playwright/no-wait-for-timeout': 'error',
      'playwright/no-skipped-test': 'off',
    },
  },
]
