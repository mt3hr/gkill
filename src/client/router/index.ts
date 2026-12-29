import { createRouter, createWebHistory } from 'vue-router'
import { install_dialog_history_pop_listener } from '@/classes/use-dialog-history-stack'

// 画面は開いたときに読み込む（最初に読む JS を小さくするため）。
// サーバのバージョンが入れ替わった直後に古いチャンクが読めないときは、main.ts の
// vite:preloadError の処理（classes/chunk-load-recovery.ts）が1回だけ読み込み直す

// ダイアログを閉じるための「戻る」を vue-router に見せないため、必ず createWebHistory() より前に呼ぶ
install_dialog_history_pop_listener()

const router = createRouter({
  history: createWebHistory(import.meta.env.BASE_URL),
  routes: [
    {
      path: '/',
      name: 'login',
      component: () => import('@/pages/login-page.vue'),
    },
    {
      path: '/kftl',
      name: 'kftl',
      component: () => import('@/pages/kftl-page.vue'),
    },
    {
      path: '/mi',
      name: 'mi',
      component: () => import('@/pages/mi-page.vue'),
    },
    {
      path: '/rykv',
      name: 'rykv',
      component: () => import('@/pages/rykv-page.vue'),
    },
    {
      path: '/kyou',
      name: 'kyou',
      component: () => import('@/pages/kyou-page.vue'),
    },
    {
      path: '/mkfl',
      name: 'mkfl',
      component: () => import('@/pages/mkfl-page.vue'),
    },
    {
      path: '/playing',
      name: 'playing',
      component: () => import('@/pages/playing-time-is-page.vue'),
    },
    {
      path: '/saihate',
      name: 'saihate',
      component: () => import('@/pages/saihate-page.vue'),
    },
    {
      path: '/dashboard',
      name: 'dashboard',
      component: () => import('@/pages/dashboard-page.vue'),
    },
    {
      // 開発コードは rudbeckia。ユーザ向けの呼び名は「ポート」
      path: '/rudbeckia',
      name: 'rudbeckia',
      component: () => import('@/pages/rudbeckia-page.vue'),
    },
    {
      // 記録ビュー（ADR-0423）。新しいアカウントのデフォルト画面。画面切替メニューには載せない
      path: '/simple_record_view',
      name: 'simple_record_view',
      component: () => import('@/pages/simple-record-view-page.vue'),
    },
    {
      path: '/set_new_password',
      name: 'set_new_password',
      component: () => import('@/pages/set-new-password-page.vue'),
    },
    {
      path: '/register_first_account',
      name: 'register_first_account',
      component: () => import('@/pages/register-first-account-page.vue')
    },
    {
      // 旧パス。ブックマークや古い資料からのアクセスを新パスへ転送する。
      // reset_token クエリが抜けると初回セットアップが通らないので引き継ぐこと。
      path: '/regist_first_account',
      redirect: (to) => ({ path: '/register_first_account', query: to.query }),
    },
    {
      path: '/shared_page',
      name: 'shared_page',
      component: () => import('@/pages/shared-page.vue'),
    },
    {
      // 旧パス。共有URLは配布済みで再発行できないので受け続ける。
      // **コンポーネントの setup から router.replace してはいけない。**
      // ここは `<script setup>` に top-level await のある非同期コンポーネントで、
      // 初回ナビゲーションの解決中にその中から新しいナビゲーションを始めると
      // 遷移が完了しなくなる（page.goto が60秒待っても返らない）。
      // これまでは share_id が無いと `query.share_id!.toString()` が throw して
      // setup 全体が失敗していたため、**redirect 自体が一度も実行されず**、この問題に気づけなかった。
      // /regist_first_account と同じく、ルータの redirect で置き換える。
      // query をそのまま引き継ぐので share_id も残る
      path: '/shared_mi',
      redirect: (to) => ({ path: '/shared_page', query: to.query }),
    },
  ]
})

export default router
