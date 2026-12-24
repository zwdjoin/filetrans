#!/bin/bash
# 快鸽内核端到端测试（不依赖界面，Linux/macOS 均可跑）
# 覆盖：目录结构、断点续传、已完整跳过、重名改名、路径穿越防护
#
# 用法: ./tests/kernel-e2e.sh [内核二进制路径]
#   默认使用 ./qp-core-test，若不存在则自动 go build 一份
set -u

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
CORE="${1:-$ROOT/qp-core-test}"
PORT=18801
BASE="http://127.0.0.1:$PORT"
WORK="$(mktemp -d)"
INBOX="$WORK/inbox"
SRC="$WORK/src"
CORE_PID=""
FAIL=0

ok()   { echo "  ✓ $1"; }
bad()  { echo "  ✗ $1"; FAIL=$((FAIL+1)); }

cleanup() {
  [ -n "$CORE_PID" ] && kill "$CORE_PID" 2>/dev/null
  wait 2>/dev/null
  rm -rf "$WORK"
}
trap cleanup EXIT

if [ ! -x "$CORE" ]; then
  echo "编译测试用内核 …"
  ( cd "$ROOT" && go build -o "$CORE" . ) || { echo "编译失败"; exit 1; }
fi

mkdir -p "$INBOX" "$SRC/相册/2024" "$SRC/资料"
head -c 1048576 /dev/urandom > "$SRC/相册/2024/大图.bin"
echo "封面说明" > "$SRC/相册/封面.txt"
echo "资料内容" > "$SRC/资料/说明.md"

"$CORE" -port $PORT -no-open -auto-accept -dir "$INBOX" -name 测试接收 -instance "$WORK/i.json" > "$WORK/core.log" 2>&1 &
CORE_PID=$!
for _ in $(seq 1 40); do
  curl -s -m 1 "$BASE/api/info" > /dev/null 2>&1 && break
  sleep 0.25
done
curl -s -m 2 "$BASE/api/info" > /dev/null || { echo "内核未启动"; cat "$WORK/core.log"; exit 1; }

enc() { python3 -c "import urllib.parse,sys;print(urllib.parse.quote(sys.argv[1]))" "$1"; }
offer() { # $1=相对路径 $2=大小
  curl -s -X POST "$BASE/api/offer" -H 'Content-Type: application/json' \
    -d "{\"from\":{\"id\":\"t\",\"name\":\"测试端\",\"os\":\"linux\"},\"files\":[{\"name\":\"$(basename "$1")\",\"path\":\"$1\",\"size\":$2}]}"
}
offer_id() { python3 -c "import json,sys;print(json.load(sys.stdin)['offer_id'])"; }
offer_offset() { python3 -c "import json,sys;d=json.load(sys.stdin);print(d['files'][0].get('offset',0))"; }

echo "=== 1. 目录结构 ==="
OID=$(offer "相册/2024/大图.bin" 1048576 | offer_id)
curl -s -X POST "$BASE/api/upload?offer=$OID" -H "Content-Type: application/octet-stream" \
  -H "X-QP-Rel: $(enc '相册/2024/大图.bin')" -H "X-QP-Offset: 0" \
  --data-binary "@$SRC/相册/2024/大图.bin" > /dev/null
if cmp -s "$SRC/相册/2024/大图.bin" "$INBOX/相册/2024/大图.bin"; then
  ok "子目录按原层级重建，内容一致"
else
  bad "目录结构或内容不对"; find "$INBOX" | sed 's/^/      /'
fi

echo "=== 2. 断点续传 ==="
rm -rf "$INBOX/相册"
head -c 400000 "$SRC/相册/2024/大图.bin" > "$WORK/half.bin"
OID=$(offer "相册/2024/大图.bin" 1048576 | offer_id)
curl -s -X POST "$BASE/api/upload?offer=$OID" -H "Content-Type: application/octet-stream" \
  -H "X-QP-Rel: $(enc '相册/2024/大图.bin')" -H "X-QP-Offset: 0" \
  --data-binary "@$WORK/half.bin" > /dev/null
if [ -f "$INBOX/相册/2024/大图.bin.qpdownloading" ]; then
  ok "未收满的数据保留为 .qpdownloading，未落成正式文件"
else
  bad "不完整的数据被当成了完整文件"
fi
RESP=$(offer "相册/2024/大图.bin" 1048576)
OFF=$(echo "$RESP" | offer_offset)
OID=$(echo "$RESP" | offer_id)
[ "$OFF" = "400000" ] && ok "协商返回续传起点 $OFF" || bad "续传起点异常: $OFF"
tail -c +$((OFF+1)) "$SRC/相册/2024/大图.bin" > "$WORK/rest.bin"
curl -s -X POST "$BASE/api/upload?offer=$OID" -H "Content-Type: application/octet-stream" \
  -H "X-QP-Rel: $(enc '相册/2024/大图.bin')" -H "X-QP-Offset: $OFF" \
  --data-binary "@$WORK/rest.bin" > /dev/null
cmp -s "$SRC/相册/2024/大图.bin" "$INBOX/相册/2024/大图.bin" \
  && ok "续传后文件完整" || bad "续传后内容不一致"

echo "=== 3. 已完整则跳过 ==="
OFF2=$(offer "相册/2024/大图.bin" 1048576 | offer_offset)
[ "$OFF2" = "1048576" ] && ok "已完整时 offset=文件大小，发送端会跳过" || bad "未识别已完整: offset=$OFF2"

echo "=== 4. 重名改名 ==="
echo "不同内容" > "$WORK/small.txt"
OID=$(offer "相册/2024/大图.bin" 13 | offer_id)
curl -s -X POST "$BASE/api/upload?offer=$OID" -H "Content-Type: application/octet-stream" \
  -H "X-QP-Rel: $(enc '相册/2024/大图.bin')" -H "X-QP-Offset: 0" \
  --data-binary "@$WORK/small.txt" > /dev/null
if [ -f "$INBOX/相册/2024/大图 (1).bin" ] && cmp -s "$SRC/相册/2024/大图.bin" "$INBOX/相册/2024/大图.bin"; then
  ok "同名不同大小另存为「大图 (1).bin」，原文件未被覆盖"
else
  bad "重名处理不对"; ls "$INBOX/相册/2024/" | sed 's/^/      /'
fi

echo "=== 5. 路径穿越防护 ==="
OID=$(offer "../../../tmp/qp-evil-$$.txt" 13 | offer_id)
curl -s -X POST "$BASE/api/upload?offer=$OID" -H "Content-Type: application/octet-stream" \
  -H "X-QP-Rel: $(enc '../../../tmp/qp-evil-'$$'.txt')" -H "X-QP-Offset: 0" \
  --data-binary "@$WORK/small.txt" > /dev/null
if [ -f "/tmp/qp-evil-$$.txt" ]; then
  bad "文件逃出了保存目录"
else
  ok "穿越路径被收敛到保存目录内"
fi

echo "=== 6. 并发落盘与请求体上限 ==="
head -c 1048576 /dev/urandom > "$WORK/race-a.bin"
head -c 1048576 /dev/urandom > "$WORK/race-b.bin"
OID=$(offer "race.bin" 1048576 | offer_id)
curl -sS -o "$WORK/race-a.out" -w "%{http_code}" -X POST "$BASE/api/upload?offer=$OID" \
  -H "Content-Type: application/octet-stream" -H "X-QP-Rel: race.bin" -H "X-QP-Offset: 0" \
  --data-binary "@$WORK/race-a.bin" > "$WORK/race-a.status" &
RACE_A=$!
curl -sS -o "$WORK/race-b.out" -w "%{http_code}" -X POST "$BASE/api/upload?offer=$OID" \
  -H "Content-Type: application/octet-stream" -H "X-QP-Rel: race.bin" -H "X-QP-Offset: 0" \
  --data-binary "@$WORK/race-b.bin" > "$WORK/race-b.status" &
RACE_B=$!
wait "$RACE_A" || true
wait "$RACE_B" || true
if [ "$(cat "$WORK/race-a.status")" = "200" ] && [ "$(cat "$WORK/race-b.status")" = "200" ] \
  && { cmp -s "$WORK/race-a.bin" "$INBOX/race.bin" || cmp -s "$WORK/race-b.bin" "$INBOX/race.bin"; }; then
  ok "并发同目标上传串行落盘，最终内容与一个完整请求一致"
else
  bad "并发同目标上传发生截断、交叉写入或错误响应"
fi

printf four > "$WORK/too-large.bin"
OID=$(offer "limited.bin" 3 | offer_id)
CODE=$(curl -sS -o "$WORK/too-large.out" -w "%{http_code}" -X POST "$BASE/api/upload?offer=$OID" \
  -H "Content-Type: application/octet-stream" -H "X-QP-Rel: limited.bin" -H "X-QP-Offset: 0" \
  --data-binary "@$WORK/too-large.bin")
if [ "$CODE" = "413" ] && [ ! -e "$INBOX/limited.bin" ]; then
  ok "超过协商大小的请求返回 413，未生成正式文件"
else
  bad "超限请求状态或落盘结果不对（HTTP $CODE）"
fi

echo "=== 7. multipart 兼容 ==="
rm -rf "$INBOX/相册"
# 6a 旧客户端：不带路径头，只能按文件名落盘
OID=$(offer "相册/封面.txt" 13 | offer_id)
curl -s -X POST "$BASE/api/upload?offer=$OID" -F "file=@$SRC/相册/封面.txt" > /dev/null
cmp -s "$SRC/相册/封面.txt" "$INBOX/封面.txt" \
  && ok "旧版 multipart（无路径头）可用，按文件名落盘" || bad "旧版 multipart 失败"
# 6b 命令行客户端：multipart + X-QP-Rel，保留目录
rm -rf "$INBOX/相册" "$INBOX/封面.txt"
OID=$(offer "相册/封面.txt" 13 | offer_id)
curl -s -X POST "$BASE/api/upload?offer=$OID" -H "X-QP-Rel: $(enc '相册/封面.txt')" \
  -F "file=@$SRC/相册/封面.txt" > /dev/null
cmp -s "$SRC/相册/封面.txt" "$INBOX/相册/封面.txt" \
  && ok "multipart + 路径头保留目录结构" || bad "multipart 路径头未生效"

echo
if [ "$FAIL" -eq 0 ]; then
  echo "全部通过"
else
  echo "失败 $FAIL 项"
fi
exit $([ "$FAIL" -eq 0 ] && echo 0 || echo 1)
