#!/usr/bin/env bash
# Проверка всех ручек сервиса. Запуск: bash test_api.sh [адрес]

BASE="${1:-http://localhost:8080}"
JSON='Content-Type: application/json'
PASS=0
FAIL=0

# check "что проверяем" код "фрагмент ответа" аргументы_curl
check() {
  local name="$1" want="$2" text="$3" out
  shift 3
  out=$(curl -s -i --max-time 10 "$@")
  CODE=$(printf '%s' "$out" | head -n 1 | awk '{print $2}')
  RESPONSE="$out"
  BODY=$(printf '%s' "$out" | tail -n 1)
  if [[ "$CODE" == "$want" && "$RESPONSE" == *"$text"* ]]; then
    PASS=$((PASS + 1))
    echo "OK   $name -> $CODE"
  else
    FAIL=$((FAIL + 1))
    echo "FAIL $name -> получено ${CODE:-нет ответа}, ожидалось $want $text"
  fi
  echo "     $BODY"
}

update_id() {
  printf '%s' "$BODY" | sed -nE 's/.*"update_id":"([^"]+)".*/\1/p'
}

# GET /healthz: сервис жив
check "healthz" 200 '"status":"ok"' "$BASE/healthz"
# GET /readyz: есть связь с БД
check "readyz" 200 '"status":"ok"' "$BASE/readyz"

# POST EUR/MXN: принято в работу, в ответе update_id
check "создать обновление" 202 '"update_id"' -X POST "$BASE/quotes/updates" -H "$JSON" -d '{"pair":"EUR/MXN"}'
ID=$(update_id)

# Ждём, пока воркер обработает задачу (до 15 секунд)
for _ in {1..15}; do
  curl -s --max-time 5 "$BASE/quotes/updates/$ID" | grep -qE '"status":"(done|failed)"' && break
  sleep 1
done

# GET по ID: статус done и цена
check "котировка по ID" 200 '"price"' "$BASE/quotes/updates/$ID"
# GET последней котировки той же пары
check "последняя котировка" 200 '"status":"done"' "$BASE/quotes/latest?pair=EUR/MXN"

# Идемпотентность: новый ключ на каждый запуск
KEY="test-$(date +%s)-$RANDOM"
# Первый запрос с ключом: 202
check "новый ключ" 202 '"update_id"' -X POST "$BASE/quotes/updates" -H "$JSON" -H "Idempotency-Key: $KEY" -d '{"pair":"USD/BYN"}'
FIRST=$(update_id)
# Повтор: 202 и заголовок о повторе
check "повтор ключа" 202 'Idempotency-Replayed: true' -X POST "$BASE/quotes/updates" -H "$JSON" -H "Idempotency-Key: $KEY" -d '{"pair":"USD/BYN"}'
# Повтор обязан вернуть тот же ID
if [[ -n "$FIRST" && "$(update_id)" == "$FIRST" ]]; then
  PASS=$((PASS + 1)); echo "OK   тот же update_id"
else
  FAIL=$((FAIL + 1)); echo "FAIL update_id отличается"
fi
# Тот же ключ с другой парой: 422
check "ключ с другой парой" 422 'idempotency_conflict' -X POST "$BASE/quotes/updates" -H "$JSON" -H "Idempotency-Key: $KEY" -d '{"pair":"EUR/USD"}'

# Валюта не из списка: 400
check "неизвестная валюта" 400 'unsupported_currency' -X POST "$BASE/quotes/updates" -H "$JSON" -d '{"pair":"EUR/GBP"}'
# Одинаковые валюты: 400
check "одинаковые валюты" 400 'same_currency' -X POST "$BASE/quotes/updates" -H "$JSON" -d '{"pair":"USD/USD"}'
# Пара без слеша: 400
check "неверный формат пары" 400 'invalid_pair' -X POST "$BASE/quotes/updates" -H "$JSON" -d '{"pair":"EURUSD"}'
# Оборванный JSON: 400
check "битый JSON" 400 'invalid_json' -X POST "$BASE/quotes/updates" -H "$JSON" -d '{'
# Без Content-Type: application/json: 415
check "неверный Content-Type" 415 'unsupported_media_type' -X POST "$BASE/quotes/updates" -d '{"pair":"EUR/USD"}'
# ID не в формате UUID: 400
check "неверный ID" 400 'invalid_id' "$BASE/quotes/updates/123"
# Несуществующий UUID: 404
check "неизвестный ID" 404 'not_found' "$BASE/quotes/updates/00000000-0000-0000-0000-000000000000"
# latest без параметра pair: 400
check "latest без пары" 400 'invalid_pair' "$BASE/quotes/latest"
# DELETE не поддерживается: 405
check "неверный метод" 405 '' -X DELETE "$BASE/quotes/updates"

echo
echo "Успешно: $PASS, с ошибкой: $FAIL"
[[ $FAIL -eq 0 ]]