package reps

import "time"

// IDFKyou はファイルの記録です。
//
// 記録が入っている rep と、ファイルが置いてある rep は別になりえます。編集は、いつも書き込み先の rep へ新しいバージョンを足し、
// ファイルは元のフォルダから動かさないためです。**この2つを混ぜないこと**（documents/adr/0238-separate-record-rep-from-file-rep.md）。
type IDFKyou struct {
	IsDeleted bool `json:"is_deleted"`

	ID string `json:"id"`

	// RepName は、記録が入っている rep の名前です。ファイルの場所には使いません。
	RepName string `json:"rep_name"`

	RelatedTime time.Time `json:"related_time"`

	DataType string `json:"data_type"`

	CreateTime time.Time `json:"create_time"`

	CreateApp string `json:"create_app"`

	CreateDevice string `json:"create_device"`

	CreateUser string `json:"create_user"`

	UpdateTime time.Time `json:"update_time"`

	UpdateApp string `json:"update_app"`

	UpdateUser string `json:"update_user"`

	UpdateDevice string `json:"update_device"`

	// TargetRepName は、ファイルが置いてある rep の名前です。DB の TARGET_REP_NAME 列に入ります。
	// 空なら、記録と同じ rep にあります。rep から読んだ記録には、実在する rep の名前が必ず入っています。
	TargetRepName string `json:"-"`

	TargetFile string `json:"file_name"`

	FileURL string `json:"file_url"`

	IsImage bool `json:"is_image"`

	IsVideo bool `json:"is_video"`

	IsAudio bool `json:"is_audio"`

	IsZip bool `json:"is_zip"`

	ContentPath string `json:"-"`
}
