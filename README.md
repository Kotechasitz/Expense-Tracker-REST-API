# Expense Tracker REST API

REST API (Representational State Transfer Application Programming Interface) สำหรับบันทึกรายรับ-รายจ่าย และสรุปยอดรายเดือน
เขียนด้วย Go ล้วน: `net/http` (ServeMux แบบ method + path ของ Go 1.22+) และ SQLite ผ่าน `modernc.org/sqlite` (ไม่ต้องใช้ CGO)

## วิธีรัน

```bash
go run .            # รันเซิร์ฟเวอร์ (ค่าเริ่มต้น http://localhost:8081)
go test ./...       # รันเทสต์ทั้งหมด
```

## Environment variables

| ตัวแปร | ค่าเริ่มต้น | ความหมาย |
|---|---|---|
| `PORT` | `8081` | พอร์ตที่เซิร์ฟเวอร์รับ request |
| `DB_PATH` | `expenses.db` | path ของไฟล์ SQLite (สร้างตารางให้เองตอนเริ่ม) |

## รูปแบบข้อมูล

```json
{
  "id": 1,
  "type": "expense",
  "amount": 150.25,
  "category": "food",
  "note": "ข้าวกลางวัน",
  "date": "2026-12-01",
  "created_at": "2026-12-01T05:30:00Z"
}
```

- `type`: `income` หรือ `expense`
- `amount`: จำนวนเงินเป็นบาท ทศนิยมไม่เกิน 2 ตำแหน่ง ต้องมากกว่า 0 (ภายในเก็บเป็นสตางค์แบบจำนวนเต็ม ไม่ใช้ float)
- `category`: จำเป็นต้องมี / `note`: ไม่บังคับ
- `date`: รูปแบบ `YYYY-MM-DD`
- error ทุกตัวตอบเป็น `{"error": "..."}` — 400 ข้อมูลผิด, 404 ไม่พบ id, 500 ข้อผิดพลาดฝั่งเซิร์ฟเวอร์

## ตัวอย่าง curl

```bash
# สร้างรายการ -> 201
curl -X POST http://localhost:8081/transactions \
  -H "Content-Type: application/json" \
  -d '{"type":"expense","amount":150.25,"category":"food","note":"lunch","date":"2026-12-01"}'

# ดูทั้งหมด (เรียงวันที่ใหม่ -> เก่า) -> 200
curl http://localhost:8081/transactions

# กรองตามเดือนและประเภท
curl "http://localhost:8081/transactions?month=2026-12&type=expense"

# ดูรายการเดียว -> 200 / 404
curl http://localhost:8081/transactions/1

# แก้ไขทั้งรายการ (ต้องส่งครบทุก field) -> 200 / 404
curl -X PUT http://localhost:8081/transactions/1 \
  -H "Content-Type: application/json" \
  -d '{"type":"expense","amount":99.50,"category":"food","date":"2026-12-02"}'

# ลบ -> 204 / 404
curl -X DELETE http://localhost:8081/transactions/1

# สรุปรายเดือน (ต้องระบุ month) -> 200
curl "http://localhost:8081/summary?month=2026-12"
```

ตัวอย่างผลลัพธ์ของ `/summary`:

```json
{
  "month": "2026-12",
  "total_income": 1000.50,
  "total_expense": 2200.00,
  "balance": -1199.50,
  "by_category": [
    {"type": "expense", "category": "food", "total": 200.00},
    {"type": "expense", "category": "rent", "total": 2000.00},
    {"type": "income", "category": "salary", "total": 1000.50}
  ]
}
```
