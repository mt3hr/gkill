"""model_test.go の正解データを作る（テストの実行には要らない。モデルの形や版を変えるときだけ使う）。

  python make_expected.py --make_tiny tiny     乱数の重みの小さなモデルと、その正解を作る
  python make_expected.py <モデルのフォルダー>   すでにあるモデルの正解（expected.json）だけを作る

要るもの: torch, transformers, sentencepiece, safetensors
"""
import json
import os
import sys

import sentencepiece
import torch
from safetensors.torch import load_file, save_file
from transformers import ModernBertConfig, ModernBertModel

MAX_TOKENS = 512
PREFIX = "検索文書: "
TEXTS = [
    "", " ", "あ", "買い物", "今日は天気がよかったので公園まで歩いた", "Fix typo in README",
    "func main() {\n\tfmt.Println(\"hello\")\n}", "１２３ＡＢＣ　全角の空白", "ﾊﾝｶｸｶﾀｶﾅ", "絵文字😀👨‍👩‍👧",
    "改行\n\n\nと　空白    の連続", "한국어 문장입니다", "Ça va très bien", "ーーーーーーーーーーーー",
    "<s>記号</s> <0x41> [MASK]", "\u0000\u0007制御文字", "買い物。" * 40, "長い文章です。" * 200,
]
TINY = {
    "model_type": "modernbert", "hidden_size": 16, "num_attention_heads": 2, "num_hidden_layers": 4,
    "intermediate_size": 32, "max_position_embeddings": 1024, "local_attention": 16,
    "global_attn_every_n_layers": 3, "global_rope_theta": 160000.0, "local_rope_theta": 10000.0,
    "norm_eps": 1e-05, "bos_token_id": 1, "eos_token_id": 2, "hidden_activation": "gelu",
    "attention_bias": False, "mlp_bias": False, "norm_bias": False,
}


def make_tiny(directory):
    from sentencepiece import sentencepiece_model_pb2 as pb

    os.makedirs(directory, exist_ok=True)
    words = ["▁", ":", "。", "検", "索", "文", "書", "検索", "文書", "検索文書", "あ", "買", "い", "物", "買い", "い物",
             "買い物", "今日", "は", "天気", "が", "よ", "かった", "公園", "長い", "文章", "です", "で", "す", "ー", "ーー",
             "ーーー", "▁the", "the", "in", "▁in", "a", "e", "i", "n", "o", "t", "1", "2", "\n", "\n\n", "▁▁", "空白", "の"]
    model = pb.ModelProto()
    model.trainer_spec.model_type = pb.TrainerSpec.UNIGRAM
    model.trainer_spec.byte_fallback = True
    model.trainer_spec.vocab_size = 3 + 256 + len(words)
    model.normalizer_spec.name = "identity"
    model.normalizer_spec.add_dummy_prefix = False
    model.normalizer_spec.remove_extra_whitespaces = False
    model.normalizer_spec.escape_whitespaces = True
    kinds = pb.ModelProto.SentencePiece
    for piece, kind in [("<unk>", kinds.UNKNOWN), ("<s>", kinds.CONTROL), ("</s>", kinds.CONTROL)]:
        model.pieces.add(piece=piece, score=0, type=kind)
    for i in range(256):
        model.pieces.add(piece="<0x%02X>" % i, score=0, type=kinds.BYTE)
    for i, word in enumerate(words):
        # 長い語ほど選ばれやすいが、同点は作らない（同点の選び方は実装しだいで、正解が定まらない）
        model.pieces.add(piece=word, score=-9 + 0.5 * len(word) - 0.037 * i, type=kinds.NORMAL)
    with open(os.path.join(directory, "tokenizer.model"), "wb") as f:
        f.write(model.SerializeToString())

    config = dict(TINY, vocab_size=len(model.pieces))
    with open(os.path.join(directory, "config.json"), "w", encoding="utf-8", newline="\n") as f:
        json.dump(config, f, indent=2)
        f.write("\n")
    torch.manual_seed(1)
    weights = {}
    for name, value in build(config).state_dict().items():
        random = torch.randn(value.shape)
        weights[name] = 1 + 0.2 * random if "norm" in name else random * (1.0 if "embeddings" in name else 0.3)
    save_file(weights, os.path.join(directory, "model.safetensors"))


def build(config):
    keys = ["hidden_size", "num_attention_heads", "num_hidden_layers", "intermediate_size", "max_position_embeddings",
            "local_attention", "global_attn_every_n_layers", "norm_eps", "vocab_size"]
    return ModernBertModel(ModernBertConfig(
        **{key: config[key] for key in keys}, bos_token_id=1, eos_token_id=2, pad_token_id=0,
        rope_parameters={
            "full_attention": {"rope_type": "default", "rope_theta": config["global_rope_theta"]},
            "sliding_attention": {"rope_type": "default", "rope_theta": config["local_rope_theta"]},
        }, attn_implementation="eager")).eval()


def make_expected(directory):
    with open(os.path.join(directory, "config.json"), encoding="utf-8") as f:
        config = json.load(f)
    model = build(config)
    model.load_state_dict(load_file(os.path.join(directory, "model.safetensors")), strict=True)
    tokenizer = sentencepiece.SentencePieceProcessor(model_file=os.path.join(directory, "tokenizer.model"))
    rows = []
    with torch.no_grad():
        for text in TEXTS:
            ids = [config["bos_token_id"]] + tokenizer.encode(PREFIX + text)[:MAX_TOKENS - 2] + [config["eos_token_id"]]
            vector = model(input_ids=torch.tensor([ids])).last_hidden_state[0].mean(0)
            vector = (vector / vector.norm()).tolist()
            # 5桁以上にすると、コミット時の検査に「座標の対」と見間違えられる。4桁でも、比べるときの誤差は十分小さい
            rows.append({"text": text, "ids": ids, "vector": [round(v, 4) for v in vector]})
    with open(os.path.join(directory, "expected.json"), "w", encoding="utf-8", newline="\n") as f:
        f.write("[\n" + ",\n".join(json.dumps(row, ensure_ascii=True, separators=(",", ":")) for row in rows) + "\n]\n")


if __name__ == "__main__":
    if sys.argv[1] == "--make_tiny":
        make_tiny(sys.argv[2])
        make_expected(sys.argv[2])
    else:
        make_expected(sys.argv[1])
