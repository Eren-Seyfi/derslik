# Aşama 1 tasarımı: iskelet, kimlik, eşleştirme, tek öğrenci görüntüsü

Tarih: 2026-12-16 · Durum: onaylandı, aşama 2 ile birlikte kodlandı

## Yapılan hali

Aşama 1 ve 2 birlikte yapıldı. Aşağıdaki metinden ayrılan yerlerde bu tablo geçerlidir.

| Konu | Yapılan |
|---|---|
| Öğretmen anahtarı | Geçici DPAPI yerine baştan Argon2id + XChaCha20-Poly1305; parola en az 8 karakter. Parola girilmeden port açılmaz |
| İzleme | Tek cihazlık "İzle/Durdur" yerine "Dersi başlat/bitir" ve tüm cihazların ızgarası (320x180, 1 FPS) |
| Cihaz yönetimi | Adlandırma, sürükleyerek veya Alt+ok ile sıralama ve silme var |
| Mesaj zarfı | `{"type": ..., "body": {...}}` |
| Aday toplama | İlk aday geldikten sonra 1,5 saniye (3 değil) |
| Gösterge süresi | 3 saniye içinde görünmezse izleme başlamaz (2 değil) |
| Görüntü adresi | `/frames/<cihaz>?s=<sıra>` |
| Başarısız izleme | Ders sürerken 10 saniyede bir yeniden denenir |
| Bekleme süresi | `internal/backoff` içindeki `Delay`: 1, 2, 4 … 60 saniye; kod ve parola için ortak |
| Audit olayları | Ek olarak `lesson_started`, `lesson_stopped`, `removed` |

"(karar)" ile işaretli maddeler proje belgesinde yoktu; tasarım sırasında seçildi ve değiştirilebilir.

## 1. Amaç

Okul laboratuvarında öğretmen, kendi öğrencilerinin ekranını yerel ağ üzerinden görebilsin. Bunu yalnızca eşleştirilmiş öğretmen bilgisayarı yapabilsin ve öğrenci izlendiğini her zaman bilsin.

Aşama sonunda çalışan akış:

1. Öğrenci bilgisayarında `sinif.exe --pair` açılır ve `K7M-4XP` gibi bir kod görünür.
2. Öğretmen "Cihaz ekle" ekranına kodu girer, iki bilgisayar eşleşir.
3. Öğrenci uygulaması normal modda öğretmene kendiliğinden bağlanır.
4. Öğretmen "İzle"ye basar. Öğrencide gösterge çıkar, ardından ekranı öğretmende görünür.
5. "Durdur" ile veya bağlantı kopunca yakalama durur ve gösterge kalkar.

### Bu aşamada yok

| Konu | Aşama |
|---|---|
| Çoklu ızgara, isimlendirme, sıralama, "Dersi başlat/bitir", öğretmen parolası | 2 |
| Büyütme, gerçek fare ve klavye, koordinat dönüşümü | 3 |
| Öğretmen yayını | 4 |
| Kurulum dosyası, Görev Zamanlayıcı, yedekleme | 5 |

### Olursa başarısız sayılacak durumlar

- Gösterge görünmeden tek bir karenin bile gönderilmesi.
- Parmak izi doğrulamasını atlayan bir ayar, parametre veya derleme.
- Kodun gizli 4 karakterinin ağda, logda veya diskte bulunması.
- Öğrenci bilgisayarında gelen bağlantı için güvenlik duvarı kuralı gerekmesi.

## 2. Yaklaşımlar ve seçimler

### Cihazı bulma

| Yol | Sonuç |
|---|---|
| Öğretmen yayın yapar, öğrenci dinler | Öğrencide gelen UDP için kural gerekir; elendi |
| **Öğrenci yayın yapar, öğretmen yanıtlar** | **Seçildi.** Windows, yayına gelen tekil yanıtı varsayılan olarak 3 saniye kabul eder |
| Yalnızca elle IP | Her bilgisayarda ek iş; yedek yol olarak kaldı |

### PAKE

Seçilen: `github.com/the-sarge/cpace` v0.1.3. İki tarafın kimliğini zorunlu tutar ve açık anahtar doğrulaması yapar.

- `mendsec/cpace`: kısa ve okunaklı, ama kimlikleri bağlamak çağırana kalıyor. Yedek aday.
- `schollz/pake`: yaygın, ama standart dışı bir protokol ve anahtar doğrulaması yok.
- `bytemare/cpace`: kendini kavram kanıtı sayıyor, anahtar doğrulaması yok.
- `backkem/spake2-go`: Mayıs 2025'ten beri güncellenmemiş, ön sürüm bağımlılığı var.

**Bilinen risk:** Hiçbiri için bağımsız denetim bulunamadı ve seçilen kütüphane kendini üretime hazır saymıyor. Bu yüzden yalnızca `internal/pairing/pake.go` tarafından import edilir.

### Eşleştirme ve oturum bağlantısını ayırma

| Yol | Sonuç |
|---|---|
| Tek port, bağlantı türüne ALPN ile karar verme | Go'nun HTTP sunucusu özel ALPN değerli bağlantıyı WebSocket'e taşımaz; ek katman gerekir |
| **İki ayrı TCP portu** | **Seçildi (karar).** Eşleşmemiş bağlantı, oturum kodunun bulunduğu porta hiç ulaşamaz |

## 3. Paketler

```
main.go                  rolü okur, yalnızca o rolü başlatır
internal/
  protocol/              mesajlar, kare başlığı, sınırlar, sürüm
  identity/              anahtar, sertifika, TLS yapılandırması, anahtar koruma
  discovery/             UDP mesajları, yerel adres denetimi
  pairing/               kod, deneme sınırı, PAKE, eşleştirme akışı
  capture/               Capturer; Windows ve sahte sürüm; JPEG kodlama
  input/                 Injector; loglayan sahte sürüm
  stream/                yalnızca en yeni kareyi tutan kuyruk
  config/                rol, veri klasörü, dosya yazma, geliştirme parametreleri
  student/  teacher/     rol mantığı ve Wails servisleri
frontend/src/
  student/  teacher/  pair/  indicator/  shared/
```

- `student` ve `teacher` birbirini import etmez; bunu bir test denetler.
- Rol paketleri ekran, girdi ve pencereye yalnızca interface üzerinden erişir.
- Modül adı `derslik`, çıktı `sinif.exe`.

### Bağımlılıklar

Go: Wails v3.1.0, `kbinani/screenshot`, `coder/websocket`, `x/image`, `x/crypto`, `x/sys`, `the-sarge/cpace` (onunla `gtank/ristretto255` ve `filippo.io/edwards25519`). Arayüz: Wails Svelte şablonundakiler (Svelte 5, Vite, TypeScript, `@wailsio/runtime`). Başka paket eklenmez.

`kbinani/screenshot` yalnızca Windows derlemesinde import edilir. `x/crypto` gerçek kullanımı başlayana kadar (aşama 2, Argon2id) doğrudan bağımlılık olarak eklenmez.

## 4. Roller, derleme ve veri

### Rol

- `role.json` içinden okunur: `{"role":"student"}` veya `{"role":"teacher"}`.
- Dosya yoksa ya da bozuksa uygulama hata gösterip çıkar; varsayılan rol yoktur.
- `--pair` öğretmen rolünde çalışmaz.

### Derleme etiketleri

| Derleme | Etiket | `--role`, `--data-dir`, sahte yakalayıcı, loopback |
|---|---|---|
| Yayın | `production` | kapalı |
| Etiketsiz | yok | kapalı |
| Geliştirme | `sinifdev` | açık |

Kapalı derlemede bu parametreler sessizce yok sayılmaz, hata verir. Linux'ta Wails için CGO gerekir; Windows derlemesi `CGO_ENABLED=0` ile yapılır.

### Dosyalar

```
%ProgramData%\Sinif\
  role.json                  yönetici yazar, kullanıcı okur
  student\identity.json      sertifika ve korunan anahtar; yönetici yazar, kullanıcı okur
  student\pairing.json       öğretmen parmak izi, adı, elle girilen IP; yönetici yazar, kullanıcı okur
  teacher\identity.json      kullanıcılar okur ve yazar
  teacher\devices.json       kullanıcılar okur ve yazar
  teacher\logs\audit.jsonl   kullanıcılar okur ve yazar
```

- **Öğretmen verisi ortaktır:** Öğretmen bilgisayarındaki tüm Windows hesapları aynı kimliği ve cihaz listesini kullanır. Standart bir kullanıcı bu dosyaları silebilir veya bozabilir. Aşama 2'de kimlik parolayla şifrelenir.
- **Öğrenci anahtarı:** DPAPI makine kapsamıyla korunur. Öğrenci kendi bilgisayarının anahtarını okuyabilir; bu bilinen sınırdır. Bu anahtar yalnızca o bilgisayar adına öğretmene bağlanmaya yarar.
- **Öğretmen anahtarı (geçici):** Aşama 2'ye kadar DPAPI makine kapsamı. Aşama 2'de test cihazları yeniden eşleştirilir; geçiş kodu yazılmaz.
- **Linux geliştirme:** Dosya izni `0600`. Veri klasörü her rol için `--data-dir` ile verilir.
- Dosyalar geçici dosyaya yazılıp yeniden adlandırılarak değiştirilir.
- `--pair`, öğrenci klasörünün sahibini ve izinlerini her açılışta düzeltir. Klasör bir bağlantı noktasıysa (junction) durur. Böylece standart kullanıcı klasörü önceden oluşturup sahiplenemez.

## 5. Kimlik ve TLS

- Anahtar Ed25519, sertifika self-signed. Parmak izi, sertifikanın DER halinin SHA-256 özetidir. (karar)
- Öğrenci kimliği ilk `--pair` açılışında, öğretmen kimliği ilk açılışta üretilir. Kurulumda üretilmediği için eşleştirme öncesi alınan disk imajı kimliği çoğaltmaz. (Aşama 5'te değişti: normal kurulum kimliği üretir, `/IMAGE` üretmez.)
- Yalnızca TLS 1.3. Oturum sürdürme (session ticket) kapalı.
- Sertifika tarihi denetlenmez: güven parmak izinden gelir ve laboratuvar bilgisayarlarında saat yanlış olabilir. (karar)

`internal/identity/tls.go`, TLS yapılandırmasının kurulduğu tek yerdir ve üç kurucu sunar:

| Kurucu | Doğrulama |
|---|---|
| `SessionServer(isPaired)` | İstemci sertifikası zorunlu; parmak izi kayıtlı değilse el sıkışma reddedilir |
| `SessionClient(teacherFP)` | Sunucu parmak izi birebir eşleşmezse reddedilir |
| `PairingConfig()` | Tek geçerli sertifika zorunlu; sonuç "doğrulanmamış" sayılır |

`InsecureSkipVerify` yalnızca bu dosyada, her zaman `VerifyConnection` ile birlikte kullanılır. Eksik veya boş parmak izi, yapılandırma kurulurken hata verir. Eşleştirme bağlantısı ayrı bir Go türüdür (`UnverifiedConn`); oturum kodu bu türü kabul etmez.

## 6. Ağ

| Port (karar) | Dinleyen | Ne zaman |
|---|---|---|
| UDP 47600 | öğretmen | uygulama açıkken |
| TCP 47601, oturum | öğretmen | uygulama açıkken |
| TCP 47602, eşleştirme | öğretmen | yalnızca "Cihaz ekle" ekranı açıkken |

Port doluysa öğretmen "Uygulama bu bilgisayarda başka bir oturumda açık olabilir" mesajını görür.

### Yerel adres denetimi

Yalnızca IPv4: 10.0.0.0/8, 172.16.0.0/12, 192.168.0.0/16 ve 169.254.0.0/16. Loopback yalnızca `sinifdev` derlemesinde açıktır. Denetim bağlanırken, bağlantı kabul ederken ve UDP paketi alırken yapılır; elle girilen IP de buna uyar. (karar)

### UDP mesajları

JSON, en fazla 512 bayt. Her mesajda sabit `magic`, protokol sürümü ve 16 bayt rastgele `nonce` bulunur; yanıt aynı `nonce` değerini taşır.

| Mesaj | Yön | İçerik |
|---|---|---|
| `pair_seek` | öğrenci → yayın | kodun ilk 2 karakteri |
| `pair_offer` | öğretmen → öğrenci | eşleştirme portu |
| `find_teacher` | öğrenci → yayın | kayıtlı öğretmenin parmak izi |
| `teacher_here` | öğretmen → öğrenci | oturum portu |

- Yayın, her etkin ağ kartının yayın adresine yapılır. `pair_seek` saniyede bir, `find_teacher` yeniden deneme aralığında gönderilir.
- Öğrenci, yanıtın içindeki bir adrese değil paketin geldiği adrese bağlanır.
- Bu mesajlar yalnızca nereye bağlanılacağını söyler. Kimliği TLS belirler.

**Yedek yol:** Elle IP girilmişse yayın beklenmeden doğrudan o adrese bağlanılır. IP, `--pair` ekranında girilir ve eşleşme kaydında saklanır.

## 7. Eşleştirme

### Kod

- 6 karakter, `crypto/rand`, 32 karakterlik alfabe: `23456789ABCDEFGHJKLMNPQRSTUVWXYZ`.
- İlk 2 karakter cihazı bulur. Son 4 karakter gizlidir (yaklaşık 1 milyon olasılık).
- Girişte boşluk ve tire atılır, harfler büyütülür. Büyütme Türkçe kurallarla yapılmaz (`i` → `I` olur ve reddedilir).
- Gizli kısım, loga yazılınca `[gizli]` görünen ayrı bir türde tutulur.
- 10 dakika dolunca, başarılı eşleşmeden ve 5 hatalı denemeden sonra yenilenir.

### Akış

```
Öğrenci (--pair)                              Öğretmen ("Cihaz ekle")
                                              kod girilir: K7 + gizli 4
pair_seek "K7"  ── UDP yayın ──────────────▶
                ◀───────────── pair_offer ──
TLS + WebSocket ── 47602 ──────────────────▶
pair_hello {sürüm, bilgisayar adı} ────────▶  birden fazla aday varsa öğretmen seçer
                ◀──────── pake_a ───────────
deneme sayılır, sonra pake_b ──────────────▶  öğrencinin kodu bildiği doğrulanır
                ◀──────── pake_c ───────────
öğretmenin kodu bildiği doğrulanır
pairing.json yazılır, pair_done ───────────▶  devices.json yazılır
```

- Öğretmen, kod girildikten sonra adayları 3 saniye toplar; 10 saniye içinde aday çıkmazsa "Bu kodla bekleyen bilgisayar bulunamadı" der.
- Elle IP ile gelen öğrenci `pair_hello` içinde ilk 2 karakteri de gönderir; öğretmen yalnızca uyanı aday yapar.
- Bilgisayar adı doğrulanmamış bilgidir. Uzunluğu ve karakterleri denetlenir, arayüzde düz metin olarak gösterilir.

### Araya girmeye karşı bağlama

PAKE girdileri:

| Alan | Değer |
|---|---|
| Parola | gizli 4 karakter |
| Kimlikler | tarafın kendi parmak izi ve TLS'te gördüğü karşı parmak izi |
| Oturum kimliği | TLS exporter'dan türetilen 32 bayt |
| Bağlam | protokol adı, sürüm ve ilk 2 karakter |

Araya giren biri iki tarafa farklı sertifika göstermek zorundadır. Parmak izleri ve TLS oturumu uyuşmadığı için doğru kod girilse bile eşleşme başarısız olur.

### Deneme sınırı

- Sayaç öğrenci tarafındadır ve `pake_b` **gönderilmeden önce** artar, yalnızca başarıda sıfırlanır. Aksi halde saldırgan yanıtı görüp bağlantıyı keserek sınırsız deneme yapabilirdi.
- Aynı anda tek PAKE denemesi yürür.
- Bekleme süresi art arda hatalarla büyür ve kod yenilense de sıfırlanmaz. Üst sınır 60 saniyedir. Beklerken gelen denemeye kalan süre bildirilir.
- Öğretmen aynı kodu kendiliğinden yeniden denemez.

**Sana bırakılan parça:** `failureDelay(failures int) time.Duration` (`internal/pairing/limiter.go`). Testleri hazır olacak: süre azalmaz, ilk hatadan sonra en az 1 saniyedir, 60 saniyeyi geçmez. İstemezsen ben yazarım.

**Bilinen sınır:** Aynı ağdaki biri, `--pair` açıkken bilerek hatalı deneme yapıp kodu yeniletebilir. Bu eşleştirmeyi geciktirir, yetki vermez.

### Kayıt ve yarım kalma

- Önce öğrenci kaydeder ve `pair_done` gönderir, sonra öğretmen kaydeder. Onay 5 saniyede gelmezse öğretmen "Eşleştirme tamamlanmadı, yeni kodla tekrar deneyin" der.
- Zaten eşleşmiş bilgisayarda `--pair` mevcut öğretmeni gösterir. Yeni eşleşme başarıyla bitene kadar eski kayıt değişmez.
- Windows'ta yönetici yetkisi yoksa `--pair` kendini UAC ile yeniden başlatır.
- Çalışan öğrenci uygulaması kayıt değişikliğini 10 saniyede bir denetler.

## 8. Oturum protokolü

Protokol sürümü 1. Metin mesajları `{"type":..., ...}` biçiminde JSON, kareler ikili mesajdır.

| Mesaj | Yön | İçerik |
|---|---|---|
| `hello` | Ö → Öğr | protokol ve uygulama sürümü, bilgisayar adı |
| `welcome` | Öğr → Ö | protokol sürümü |
| `watch_start` | Öğr → Ö | `watchId`, en büyük genişlik ve yükseklik, FPS |
| `watch_started` | Ö → Öğr | `watchId`; gösterge göründükten sonra |
| `watch_stop` | Öğr → Ö | `watchId` |
| `watch_stopped` | Ö → Öğr | `watchId`, neden |

(Ö: öğrenci, Öğr: öğretmen)

- **Sürüm uyuşmazlığı:** `hello` biçimi sürümler arasında değişmez. Sürüm farklıysa öğretmen cihazı "Güncelleme gerekli" gösterir ve bağlantıyı özel kapanış koduyla kapatır; öğrenci uzun aralıkla yeniden dener.
- **Kare başlığı:** 24 bayt, big-endian: biçim (1), tür (1), ayrılmış (2), `watchId` (4), sıra no (4), yakalama zamanı ms (8), genişlik (2), yükseklik (2). Ardından JPEG gelir.
- **Sınırlar:** Metin en fazla 16 KiB, kare en fazla 4 MiB. Her taraf yalnızca kendisine gelebilecek türleri kabul eder. Bilinmeyen tür, eksik alan veya aralık dışı değer bağlantıyı kapatır.
- Öğretmen, JPEG başlığındaki ölçüyü kare başlığıyla ve istenen en büyük ölçüyle karşılaştırır. Eski `watchId` taşıyan kare atılır.
- **Canlılık:** 10 saniyede bir ping; 10 saniye yanıt yoksa bağlantı kapanır.
- **Aynı cihazdan ikinci bağlantı:** Yenisi kabul edilir, eskisi kapatılır.

### Yeniden bağlanma

Öğrenci 1 saniyeden başlayıp 30 saniyeye kadar artan, rastgele sapmalı aralıklarla dener. Öğretmen sertifikayı reddederse (cihaz silinmiş) aralık 5 dakikadır. Standart kullanıcı kaydı silemediği için eşleşme dosyası yerinde kalır; sonraki `--pair` ile değişir. Öğretmende cihaz silme düğmesi aşama 2'dedir.

## 9. Görüntü yolu

```
yakala → küçült → JPEG → tek yuvalık kuyruk → gönder → öğretmende son kare → arayüz
```

- Yalnızca birincil ekran yakalanır. (karar)
- Aşama 1 izleme ayarı: en fazla 1280x720, 5 FPS, JPEG kalitesi 70. En-boy oranı korunur, küçük ekran büyütülmez. Izgara ayarı (320x180, 1 FPS) aşama 2'de aynı alanlarla istenir. (karar)
- Kuyrukta en fazla bir kare durur; yeni kare gönderilmemiş olanın yerini alır. Gönderim 10 saniyede bitmezse bağlantı kapanır.
- Wails v3.1.0, Windows'ta arayüze akış yanıtı veremiyor. Bu yüzden Go tarafı "yeni kare var" olayı yollar, arayüz son kareyi `/frames/<cihaz>/<sıra>` adresinden ister. Yanıt `no-store` taşır, 304 kullanılmaz.
- Kareler yalnızca bellekte tutulur, izleme bitince silinir.

Sahte yakalayıcı hareketli bir desen, kare sayacı ve saat çizer. Sahte girdi sürücüsü yalnızca interface ve loglamadan ibarettir; hiçbir oturum mesajı aşama 1'de girdi gönderemez.

## 10. Gösterge

Ekranın üst ortasında, hep üstte duran, çerçevesiz küçük pencere: **"Ekranınız öğretmen tarafından izleniyor"**.

- Kapatma isteği iptal edilir, görev çubuğunda görünmez.
- Yakalama döngüsü göstergeyi bir koşul olarak alır. Her kareden önce görünürlüğü sorar; görünmüyorsa kare üretmez, izlemeyi durdurur ve öğretmene `watch_stopped` (neden: gösterge) yollar.
- Gösterge 2 saniye içinde görünmezse izleme başlamaz.
- Bağlantı kopunca izleme biter ve gösterge kalkar.

**Bilinen sınırlar:** Öğrenci süreci Görev Yöneticisi'nden sonlandırabilir; aynı süreç yakalama yaptığı için izleme de biter. Tam ekran bir uygulamanın göstergeyi örtmesi gerçek Windows'ta denenmelidir.

## 11. Arayüz

**`--pair` ekranı**

```
┌──────────────────────────────────────────────┐
│  Bu bilgisayarı öğretmenle eşleştir          │
│                                              │
│               K 7 M - 4 X P                  │
│           Yenilenmesine 08:42                │
│                                              │
│  Kodu öğretmen bilgisayarına girin.          │
│  ▸ Öğretmen bulunamıyor mu? IP adresi girin  │
└──────────────────────────────────────────────┘
```

**Öğretmen**

```
┌──────────────────────────────────────────────┐
│ Cihazlar                      [+ Cihaz ekle] │
├──────────────┬───────────────────────────────┤
│ ● LAB1-PC04  │                               │
│   Çevrimiçi  │        öğrenci ekranı         │
│   [Durdur]   │                               │
│ ○ LAB1-PC05  │                               │
│   Çevrimdışı │                               │
└──────────────┴───────────────────────────────┘
```

Aynı anda tek cihaz izlenir; başka cihazda "İzle"ye basmak öncekini durdurur. Eşleşme dosyasında birden fazla cihaz bulunabilir.

**Öğrenci:** Pencere açılmaz. Sistem tepsisindeki menü yalnızca durumu gösterir (Bağlı, Öğretmen aranıyor, Eşleştirilmemiş, İzleniyor); "Çıkış" yoktur. Her oturumda tek kopya Wails'in tek kopya özelliğiyle sağlanır; bu Windows'ta oturuma özel bir named mutex kullanır.

## 12. Log

- `audit.jsonl`: zaman, olay (`paired`, `watch_started`, `watch_stopped`), cihaz parmak izi ve adı, öğretmenin Windows hesabı, bitiş nedeni.
- Uygulama logunda anahtar, kodun gizli kısmı, PAKE mesajı ve görüntü verisi bulunmaz.
- Audit logu yazılamazsa izleme başlamaz. (karar)

## 13. Testler

| Alan | Denetlenen |
|---|---|
| Protokol | gidiş-dönüş, boyut sınırı, bozuk ve bilinmeyen mesaj, yanlış yön, sürüm uyuşmazlığı, fuzz |
| Kare atlama | yavaş alıcıda yalnızca son kare; bir yavaş alıcı diğerini bekletmez |
| Kod | alfabe, biçim, tire ve küçük harf, süre dolması, loga yazılınca gizlenme |
| Deneme sınırı | yanlış kod, 5 hata, yanıttan sonra kopan bağlantının sayılması, bekleme süresi |
| PAKE | doğru ve yanlış kod, değişen kimlik |
| Araya girme | iki TLS bağlantısını birbirine aktaran sahte vekil, doğru koda rağmen başarısız olur |
| TLS | değişmiş sertifika (iki yönde), sertifikasız ve eşleşmemiş istemci, TLS 1.2, boş parmak izi |
| Yetki | eşleştirme portunda oturum mesajının reddi; eşleştirme kapalıyken portun kapalı olması |
| Keşif | yerel olmayan adres, yanlış `nonce`, aşırı büyük paket |
| Gösterge | gösterge yoksa veya kaybolursa kare gönderilmez |
| Derleme | geliştirme parametreleri etiketsiz derlemede hata verir; `student` ve `teacher` ayrıdır |
| Uçtan uca | aynı makinede öğretmen ve öğrenci mantığı: eşleşme, bağlanma, izleme, durdurma |

Koordinat dönüşümünün testi, kodu gibi aşama 3'tedir. Süreye bağlı testler sahte saat kullanır.

Aşama sonunda `go vet ./...`, `CGO_ENABLED=1 go test -race ./...`, `svelte-check` ve CGO'suz Windows derlemesi çalıştırılır.

### Yalnızca gerçek Windows'ta denenebilecekler

- Ekran yakalama, çoklu ekran ve DPI ölçekleme
- Göstergenin tam ekran uygulamaların üstünde kalması
- DPAPI, klasör izinleri ve `--pair` için UAC
- Yayın yanıtının güvenlik duvarından geçmesi
- Sistem tepsisi ve oturum başına tek kopya

Kurulum dosyası aşama 5'te geleceği için, rolü ve klasör izinlerini ayarlayan ve öğretmende yerel alt ağ için güvenlik duvarı kuralı ekleyen küçük bir PowerShell betiği verilir: `scripts/windows-test-setup.ps1`.

## 14. Yapım sırası

1. İskelet, `config`, derleme komutları, `CLAUDE.md`
2. `protocol` ve `stream`
3. `identity`
4. `discovery`
5. `pairing`
6. `capture`, `input` ve gösterge koşulu
7. `student` ve `teacher` mantığı, uçtan uca test
8. Arayüz, sistem tepsisi, Windows sürümleri
9. Aşama sonu denetimleri ve Windows deneme adımları

Her adım kendi testleriyle biter.
