// Package child_process は、gkill が終わったら一緒に終わる子プロセスを起動する。
//
// 強制終了やクラッシュでも残らないようにする仕組みは OS ごとに違う。Windows はジョブオブジェクト、
// Linux と Android は「親が終わったらシグナルを送る」指定を使う。どちらも無い OS では、呼び出し側の停止処理だけになる。
package child_process
