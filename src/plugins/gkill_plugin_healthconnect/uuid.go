package main

import (
	"crypto/sha1"
	"encoding/hex"
)

// healthConnectNamespace は KyouID を導出するための名前空間UUID。
//
// この値は永久に変えないこと。変えると同じ日・同じ測定のKyouが別IDで作り直され、
// ユーザが付けたタグやテキストの紐付けが全部切れる。
var healthConnectNamespace = [16]byte{
	0x01, 0x1e, 0xf6, 0x9e, 0x2d, 0xd1, 0x69, 0x1d,
	0x21, 0x9f, 0x30, 0xe9, 0x91, 0x9b, 0x00, 0xaa,
}

// uuidV5 は名前空間と名前からUUIDv5を作る。
//
// gkill_plugin_fitbit と同じ実装。google/uuid を直接使わないのは、依存を増やさないため
// （uuid は sqlite 経由の間接依存でしかない）。
func uuidV5(namespace [16]byte, name string) string {
	hash := sha1.New()
	_, _ = hash.Write(namespace[:])
	_, _ = hash.Write([]byte(name))
	sum := hash.Sum(nil)

	var uuid [16]byte
	copy(uuid[:], sum[:16])
	uuid[6] = (uuid[6] & 0x0f) | 0x50 // version 5
	uuid[8] = (uuid[8] & 0x3f) | 0x80 // variant RFC4122

	encoded := make([]byte, 36)
	hex.Encode(encoded[0:8], uuid[0:4])
	encoded[8] = '-'
	hex.Encode(encoded[9:13], uuid[4:6])
	encoded[13] = '-'
	hex.Encode(encoded[14:18], uuid[6:8])
	encoded[18] = '-'
	hex.Encode(encoded[19:23], uuid[8:10])
	encoded[23] = '-'
	hex.Encode(encoded[24:36], uuid[10:16])
	return string(encoded)
}
