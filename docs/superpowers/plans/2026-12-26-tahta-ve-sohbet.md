# Tahta seçimi, yazı boyutu, döndürme, renk seçici; söz isteme ve sohbet — uygulama planı

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Tahtada her öğe seçilebilir, yazı büyütülüp küçültülür ve döndürülür, istenen renk seçilir; öğrenci söz ister, öğretmene ve sınıfa yazar, öğretmen üçünü açıp kapatır.

**Architecture:** Tahta yalnızca öğretmen arayüzündedir (`board.ts` + `Board.svelte`). Sohbet mevcut TLS oturumundan gider: öğrenci `ChatSend` gönderir, öğretmen adını koyup `ChatPost` olarak iletir; öğrenciler birbirine bağlanmaz. Öğretmende durum `teacher/chat.go`, öğrencide `student/chat.go`; pencereler kabukta.

**Tech Stack:** Go 1.27, Wails v3.1.0, Svelte 5, node:test.

**Spec:** `docs/superpowers/specs/2026-12-26-tahta-ve-sohbet-design.md`

## Global Constraints

- Arayüz metinleri Türkçe, kod adları İngilizce. Yeni bağımlılık yok.
- `student` ve `teacher` birbirini import etmez (`TestPackageBoundaries`).
- Protokol sürümü 8 → 9; `Hello`/`Welcome` ve güncelleme mesajları değişmez.
- Sohbet metni 1–500 karakter, yazdırılabilir, tek satır; diske ve audit loguna yazılmaz.
- Hız sınırı: öğrenci başına 2 saniyede bir mesaj. Geçmiş: öğretmende oda başına 200, bağlanana 40 sınıf + 40 özel.
- Üç anahtar (`hand`, `private`, `class`) kapalı başlar.
- Wails API'si için modül önbelleğindeki kaynak okunur. Svelte dosyaları svelte-autofixer ile denetlenir; `make frontend` uyarısız geçer.
- İş `main` üzerinde yapılır.

## Review Focus

1. Öğrencinin `ChatSend`'inde başka bir adın görünmesi: ad her zaman öğretmenin `devices.json`'ındaki addır.
2. Bağlanan öğrenciye giden geçmişin oturum kuyruğunu taşırması (kuyruk dolarsa oturum kesilir): kuyruk 128, geçmiş en çok 80 + birkaç ayar mesajı.
3. Anahtar kapalıyken gelen mesaj ve el kaldırma: reddedilir, iletilmez.
4. Yeniden bağlanan öğrencide mesajların ikinci kez görünmesi: öğrenci kopunca kendi listesini siler, geçmiş yeniden gelir.
5. Döndürülmüş yazının tıklama alanı ve eski (açısız) tahta dosyası: `itemAt` açıyı hesaba katar, `readItem` açısızı 0 sayar.

---

### Task 1: Tahta modeli — seçim kutusu, boyut, döndürme, renk denetimi

**Files:** Modify `frontend/src/teacher/board.ts`; Test `frontend/src/teacher/board.test.ts`

**Interfaces — Produces:**
- `Text.angle?: number` (derece; yoksa 0).
- `bounds(it: Item): { x: number; y: number; w: number; h: number }` — çizgi için noktaların kutusu (kalınlığın yarısı eklenmiş), diğerleri için kendi kutusu (döndürmeden önceki).
- `resizeText(t: Text, size: number, measure): Text` — boyut 12…400'e sınırlanır, `w/h` yeniden ölçülür, merkez yerinde kalır.
- `rotated(t: Text, angle: number): Text` — açı −180…180'e katlanır.
- `snapAngle(a: number, step = 15): number`.
- `itemAt` döndürülmüş yazıyı açının tersine çevrilmiş noktayla denetler.
- `readItem` `angle`'ı okur (−180…180), renkte yalnızca `#rrggbb` ve `#rgb` kabul eder (değişmez); `isColor(s)` dışa açılır.
- `render` yazıyı merkezi çevresinde döndürür.

- [ ] Testler: `bounds` çizgi kutusu; `resizeText` sınırlar ve merkezi korur; `rotated` 190 → −170; `snapAngle(22)` = 15; `itemAt` 90° dönmüş yazının dönmüş alanını bulur, eski alanın köşesini bulmaz; açılı tahta dosyası yazılıp okunur, açısız eski dosya 0 olur, 400° açı reddedilir.
- [ ] Testleri çalıştır (FAIL), kodu yaz, `npm test` (PASS).

### Task 2: Tahta arayüzü — seçim çerçevesi, A−/A+, döndürme tutamacı, renk seçici

**Files:** Modify `frontend/src/teacher/Board.svelte`

- `selected` her öğe türünü tutar; çerçeve `bounds` ile, yazıda `rotate(angle)` ile çizilir.
- Resim: köşe tutamacı (var). Yazı: köşe tutamacı boyutu ölçekler, üstte A−/A+, döndürme tutamacı (Shift 15°, oklar 15°), "Döndürmeyi sıfırla". Çizgi: yalnızca taşı ve sil.
- "Resmi sil" → "Seçileni sil".
- Renk: altı hazır renk + son 4 özel renk + "Başka renk" (`<input type="color">`). Seçili yazı varken renk seçimi yazının rengini değiştirir.
- Düzenleme kutusu yazının açısıyla döner.
- [ ] svelte-autofixer, `make frontend`, tarayıcıda önizleme (geçici dosyalar silinir).
- [ ] Commit: "Tahtada her öğe seçilir; yazı büyür, küçülür, döner; renk seçici".

### Task 3: Protokol

**Files:** Create `internal/protocol/chat.go`; Modify `messages.go` (Version 9, decoders); Test `internal/protocol/chat_test.go`

**Produces:**
```go
const MaxChat = 500
const (ChatToTeacher = "teacher"; ChatToClass = "class"; RoomPrivate = "private"; RoomClass = "class"; RefusedClosed = "closed"; RefusedSlow = "slow")
type ChatSettings struct{ Hand, Private, Class bool }      // teacher→student "chat_settings"
type HandRaise struct{ Up bool }                            // student→teacher "hand_raise"
type HandDown struct{}                                      // teacher→student "hand_down"
type ChatSend struct{ To, Text string }                     // student→teacher "chat_send"
type ChatPost struct{ ID uint32; Room, From string; Mine bool; Text string; At int64 } // teacher→student "chat_post"
type ChatDelete struct{ ID uint32 }                         // teacher→student "chat_delete"
type ChatRefused struct{ Reason string }                    // teacher→student "chat_refused"
func ValidChat(s string) bool
func CleanChat(s string) string // trims; "" if invalid after trimming
```
- [ ] Testler: yönler (öğrenci `chat_post` gönderemez), 501 karakter / satır sonu / boş metin reddedilir, bilinmeyen `to`/`room`/`reason` reddedilir, `From` boş olabilir.
- [ ] FAIL → kod → PASS. Commit.

### Task 4: Öğretmen tarafı

**Files:** Create `internal/teacher/chat.go`; Modify `server.go` (kuyruk 128, okuma döngüsü, register/unregister, `DeviceView.HandUp/HandAt/Unread`), `service.go`; Test `internal/e2e/chat_test.go`

**Produces (Service):**
```go
type ChatSettings struct{ Hand, Private, Class bool }
type ChatEntry struct{ ID uint32; From, FromID string; Teacher bool; Text string; At int64 }
type ChatView struct{ Settings ChatSettings; Class []ChatEntry; Hands []string /* sırayla id */; Unread int }
func (s *Service) ChatView() (ChatView, error)
func (s *Service) SetChatSettings(c ChatSettings) error
func (s *Service) SendClassChat(text string) error
func (s *Service) SendPrivateChat(id, text string) error
func (s *Service) PrivateChat(id string) ([]ChatEntry, error) // okundu sayar
func (s *Service) DeleteClassChat(msgID uint32) error
func (s *Service) LowerHand(id string) error
```
Kurallar spec'teki gibi. `StopLesson` ve anahtarın kapanması bütün elleri indirir; kopma o öğrencinin elini düşürür.

- [ ] e2e testleri (öğrenci tarafı Task 5'le birlikte geçer): anahtarlar kapalıyken red; sınıf mesajı öteki öğrenciye öğretmenin verdiği adla gider; özel mesaj yalnız ona; silme herkesten kalkar; hız sınırı; el kaldır → listede, `LowerHand` → öğrencide iner; geç bağlanan geçmişi alır; yeniden bağlanınca çift mesaj yok.

### Task 5: Öğrenci tarafı

**Files:** Create `internal/student/chat.go`; Modify `agent.go`

**Produces:**
```go
type ChatMessage struct{ ID uint32; From string; Teacher, Mine bool; Text string; At int64 }
type ChatState struct{ Connected bool; Settings protocol.ChatSettings; HandUp bool; Private, Class []ChatMessage; Refused string }
type Chat struct{ OnChange func(ChatState); OnPrivate func() /* öğretmen özel yazdı */ ; ... }
func (c *Chat) State() ChatState
func (a *Agent) RaiseHand(up bool)
func (a *Agent) SendChat(to, text string) error // kapalıysa veya geçersizse hata
```
`Agent.Chat *Chat` (NewAgent doldurur). Oturum bitince `Chat` temizlenir.
- [ ] e2e testleri geçer (`go test -race ./internal/e2e/ -run Chat`). Commit.

### Task 6: Öğretmen arayüzü

**Files:** Create `frontend/src/teacher/ChatPanel.svelte`; Modify `Lab.svelte` (Sohbet düğmesi + sayı), `DeviceTile.svelte` (✋ + "Söz verildi"), `classroom.svelte.ts` (ChatView'ü de yükler).
- [ ] autofixer, `make frontend`, tarayıcı önizlemesi. Commit.

### Task 7: Öğrenci penceresi ve menü

**Files:** Create `internal/shell/chat.go` (`ChatPage` servisi: `State`, `Send(room, text)`, `Raise(up)`, `Close`; olay `chat:state`; pencere "chat"), `frontend/src/student/Chat.svelte`; Modify `internal/shell/student.go` (menüye "Söz istiyorum", "Sohbet"), `frontend/src/main.ts`.
- [ ] `make frontend`, tarayıcı önizlemesi. Commit.

### Task 8: Belgeler ve son denetim

- `docs/kurulum.md`, `CLAUDE.md` (Durum, kurallar: sohbet öğretmenden geçer, diske yazılmaz), spec'e "Yapılan hali" gerekiyorsa.
- [ ] `make check BUILD_MODE=production` (exit 0). Commit.
