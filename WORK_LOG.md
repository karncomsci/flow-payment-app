# บันทึกงาน Flow Payment App

## 16 ธันวาคม 2026 (รอบเลือกหลายสินค้าและจำนวน)

**สถานะช่วงงาน:** ปิดงานแล้ว

### งานที่เสร็จ

- หน้า `/` เลือกได้หลาย SKU พร้อมกำหนดจำนวนต่อรายการ (1–99) แสดงรายการที่เลือกและยอดรวมก่อนไปหน้า `/pay`; หน้าชำระเงินสรุปรายการทั้งหมด ยอดรวม แล้วจ่ายครั้งเดียว
- Backend รับ `items` ใน `POST /api/v1/checkout/session` ตรวจจำนวน/ยอดรวมด้วยราคาจากฐานข้อมูล บันทึก `order_items` (migration `003_order_items`) และแก้ไขออเดอร์เดิมได้เฉพาะก่อนมีรายการชำระเงิน
- ใบเสร็จ JSON/PDF/อีเมล หน้า `/receipt/[id]` และหน้า Admin แสดงทุกรายการพร้อมจำนวน ราคาต่อหน่วย/ยอดต่อรายการ และยอดรวมที่ตรงกับยอดชำระจริง
- `catalogSubtitle` ไม่แสดงช่วงราคาแล้ว: TH `รายการสินค้า (N รายการ)`, EN `Catalog (N items)`

### ผลทดสอบ

- Go build/vet/test ผ่านทั้งหมด รวม PostgreSQL integration (multi-item create/update, admin overview, PDF item totals)
- `tsc --noEmit` และ `next build` ผ่าน
- Playwright mock ผ่าน 5/5 (1.7 นาที) ตรวจรายการ/จำนวน/ราคารวมในหน้าเลือกสินค้า หน้าชำระเงิน ยอด intent ใบเสร็จ PDF และ signed receipt แล้วอัดภาพ 21 ภาพ วิดีโอ 5 คลิป และรายงาน HTML ใหม่ใน `test-recordings.zip`
- Deploy production บน Vercel มีโค้ด commit `c579d95` แล้ว แต่ `POST /api/v1/checkout/session` ตอบ 500 เพราะฐานข้อมูล Neon ยังไม่มีตาราง `order_items`; รัน migration `003_order_items` กับ production DB แล้ว และตรวจหน้าเว็บจริงที่ `https://flow-payment-frontend.vercel.app` ผ่าน (เลือกหลายรายการพร้อมจำนวน, ไปหน้า `/pay`, Stripe Elements โหลดครบ, ไม่มี console error)
- ยังไม่ได้รันชุด Stripe Test Mode (`stripe-sandbox.spec.ts`) เพราะต้องมี Stripe sandbox + webhook listener

## 16 ธันวาคม 2026 (รอบแยกหน้าชำระเงิน)

**สถานะช่วงงาน:** ปิดงานแล้ว

### งานที่เสร็จ

- แยกหน้าเลือกสินค้า (`/`) ออกจากหน้าชำระเงิน (`/pay`) โดยหน้าเลือกสินค้าแสดงแคตตาล็อกพร้อมแถบสรุปสินค้าที่เลือกและปุ่ม "ดำเนินการชำระเงิน" ไปยัง `/pay` ส่วนหน้าชำระเงินมีปุ่มย้อนกลับไปหน้าเลือกสินค้า ฟอร์มบัตร และเมื่อชำระสำเร็จจะแสดงใบเสร็จ (กดเริ่มคำสั่งซื้อใหม่จะกลับไปหน้าเลือกสินค้า)
- ถอดคำว่า "กำหนดราคาจากเซิร์ฟเวอร์" ออกจากคำบรรยายแคตตาล็อก และเปลี่ยนป้าย "ราคาจากเซิร์ฟเวอร์" เป็น "ราคา" (ภาษาอังกฤษปรับเป็น Catalog / Price ให้ตรงกัน)
- แก้ Playwright spec ให้รองรับเส้นทางใหม่ และเพิ่มเวลารอสูงสุดของเทสเป็น 90 วินาทีเพื่อรองรับการอัดวิดีโอ/ภาพหน้าจอ

### ผลทดสอบ

- ลบผลบันทึกเก่าทั้งหมด (`test-recordings/` และ `test-recordings.zip`) แล้วรันใหม่
- Playwright mock ผ่าน 5/5 เคส (แอดมิน 2 เคส, checkout 3 เคส) ได้ภาพหน้าจอ 21 ภาพ (เพิ่ม `03b-payment-page.png`) และวิดีโอ 5 คลิป
- `go test ./...` ผ่านทุกแพ็กเกจ, `tsc --noEmit` ผ่าน, `next build` ผ่าน (มี route `/pay`)
- ยังไม่ได้รันชุด Stripe Test Mode (`stripe-sandbox.spec.ts`) เพราะต้องมี Stripe sandbox + webhook listener เฉพาะ

## 16 ธันวาคม 2026

**สถานะช่วงงาน:** ปิดงานแล้ว

### งานที่เสร็จ

- เอาป้าย Secure Session ข้อความใต้ชื่อ Checkout และแถบข้อมูลใต้ปุ่มชำระเงินออก
- เพิ่มการบันทึกภาพหน้าจอ วิดีโอ และรายงาน HTML ของ Playwright แบบเปิดใช้ตามต้องการ
- เพิ่มการเลือกออเดอร์ทดสอบในหน้า Admin เพื่อยืนยันและลบทีละรายการหรือหลายรายการ ระบบยกเลิกการลบทั้งชุดเมื่อออเดอร์ที่เลือกมีการชำระเงินค้างอยู่ และจำกัดสิทธิ์การลบไว้ที่สภาพแวดล้อมทดสอบ
- แก้ค่า Root Directory ของ Vercel เป็น `frontend` และ `backend` ตามโปรเจกต์ แก้ข้อผิดพลาด `NEXT_NO_VERSION` ใน frontend และแค็ตตาล็อกตอบ 404 จาก backend

### ผลทดสอบและการเผยแพร่

- Playwright ผ่าน 7 เคส แบ่งเป็น mock 4 เคส และ Stripe Test Mode 3 เคส โดยรันบน local app และฐานข้อมูลทดสอบแยก
- Go tests พร้อม PostgreSQL จริง, TypeScript และ production build ผ่านทั้งหมด
- Vercel deploy สำเร็จทั้ง frontend และ backend ตรวจผ่านโดเมนหลักแล้วว่าหน้า Admin เปิดได้ ระบบตอบ health check และแค็ตตาล็อกโหลดครบ 120 รายการ
- ผลบันทึกรอบเก่าถูกแทนที่ด้วยภาพตามขั้นตอน 26 ภาพ วิดีโอ 7 คลิป และรายงาน Playwright ทั้งสองชุด [ไฟล์ผลทดสอบล่าสุด](test-recordings.zip)

### Commits บน `origin/main`

- ถอดป้าย Secure Session [9f3f215](https://github.com/karncomsci/flow-payment-app/commit/9f3f215)
- เพิ่มการบันทึกผล Playwright [6e8f2b5](https://github.com/karncomsci/flow-payment-app/commit/6e8f2b5)
- ถอดข้อความประกอบหน้า Checkout [2c04d88](https://github.com/karncomsci/flow-payment-app/commit/2c04d88)
- เพิ่มการลบออเดอร์ทดสอบที่เลือก [7d28ff7](https://github.com/karncomsci/flow-payment-app/commit/7d28ff7)
