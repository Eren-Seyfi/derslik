# Tahtada seçim, yazı boyutu ve döndürme, renk seçici; söz isteme ve sohbet

## Yapılan hali (aşağıdakinden önceliklidir)

- Seçilen öğenin düğmeleri (A−, A+, 0°, Sil) araç çubuğunda değil, öğenin hemen altındaki küçük çubuktadır; araç çubuğu iki satıra inmesin diye.
- **Özel mesajlar yeni bağlantıya yeniden gönderilmez.** Öğrencinin bildirdiği kullanıcı adı kimlik değildir; aynı bilgisayara oturan başkası öncekinin özel konuşmasını almamalı. Özel konuşmayı yalnızca öğretmen saklar; bağlı olmayan öğrenciye özel mesaj yazılamaz ("Bu öğrenci şu an bağlı değil."). Bu yüzden "öğretmen sohbeti kapalıyken de yazabilir" kalır ama "bağlanana kendi özel sohbetinin son 50 mesajı gider" yoktur.
- Bağlanana sınıf sohbetinin son 40 mesajı `ChatPost.Past` ile gider (pencere açmaz, okunmamış saymaz).
- `ChatPost.Teacher` öğretmenin mesajını açıkça işaretler; öğrenci mesajının adı hiçbir zaman boş değildir (ad bulunamazsa "Öğrenci"). Kaldırılmış ya da yerine yenisi bağlanmış oturumun son mesajı atılır.
- 1.1.0'dan sonra: ders bitince sınıf geçmişi öğretmende silinir; "Öğretmen", "Hoca", "Siz" gibi okunan öğrenci adına "(öğrenci)" eklenir; öğrencinin bağlantı sonunda kuyruğu boşaltması beklemez.
- Öğretmenin üç anahtarı sohbet panelindedir ("söz isteyebilir", "öğretmene yazabilir", "sınıfa yazabilir"); panel ızgara görünümündedir, tahta açıkken görünmez.

## Amaç

Öğretmen tahtayı derste daha rahat kullansın. Sesli soru soramayan öğrencinin de bir yolu olsun: el kaldırarak söz istesin, öğretmene yazsın, sınıfla konuşsun. Bunların hepsini öğretmen açıp kapatır.

İki ayrı parça olarak yapılır: önce **A (tahta)**, sonra **B (söz ve sohbet)**.

## A. Tahta

Bu parça yalnızca öğretmenin arayüzünü değiştirir; protokole dokunmaz.

- **Seçim:** Taşı aracıyla tıklanan her öğe (yazı, çizgi, resim) kesik çizgili çerçeveyle seçilir. Çizginin çerçevesi, noktalarını içine alan kutudur. "Resmi sil" düğmesi "Seçileni sil" olur.
- **Yazı boyutu:**
  - Seçili yazının çerçevesinin üstünde **A−** ve **A+** düğmeleri bulunur. Her basış boyutu 1,2 kat değiştirir; boyut 12 ile 400 arasında kalır.
  - Köşe tutamacı, resimde olduğu gibi sürüklenerek boyutu değiştirir.
  - Yazı yeniden ölçülür (`layoutText`).
- **Döndürme:**
  - Yazıya `angle` alanı eklenir (derece, −180…180, varsayılan 0). Dönüş yazının ortası çevresinde olur.
  - Çerçevenin üstündeki yuvarlak tutamaç serbest döndürür; Shift basılıyken 15° adımlarla döner. Tutamaç odaktayken sol ve sağ ok 15° döndürür.
  - "Döndürmeyi sıfırla" düğmesi açıyı 0 yapar.
  - Döndürmenin her biri bir geri alma adımıdır.
  - Tıklama alanı (`itemAt`) noktayı yazının açısının tersine çevirerek denetler.
  - Çizim (`render`) ve dolayısıyla yayın, resim ve PDF çıktısı açıyı uygular.
  - Tahta dosyası `angle`'ı saklar. `readItem` açıyı −180…180'e sınırlar; açısı olmayan eski dosyalar 0 sayılır.
  - Döndürülmüş yazıyı düzenlemek için açılan kutu da aynı açıyla çizilir.
- **Renk seçici:**
  - Hazır altı rengin sonunda "Başka renk" düğmesi bulunur. Düğme gizli bir `<input type="color">` açar (WebView2'de Chromium'un kendi seçicisi).
  - Seçilen son 4 renk hazır renklerin yanında durur; program açıkken akılda kalır.
  - Renk yalnızca `#rrggbb` olabilir; tahta dosyasında da böyle denetlenir.
  - Seçili bir yazı varken renge basmak o yazının rengini değiştirir.

## B. Söz isteme ve sohbet

### Ne görülür

**Öğretmen**

- Üst çubukta "Sohbet" düğmesi bulunur. Okunmamış mesaj sayısı düğmenin üstünde görünür.
- Düğme sağdan bir panel açar. Panelin üstünde üç anahtar vardır: **Söz isteme**, **Öğretmenle sohbet**, **Sınıf sohbeti**. Üçü de program açılınca kapalıdır.
- Panelde iki sekme vardır:
  - **Sınıf:** ortak sohbettir. Öğretmen yazabilir ve her mesajın yanındaki düğmeyle mesajı herkesten siler.
  - **Öğrenciler:** öğrenci listesidir. Bir öğrenciye tıklanınca onunla olan özel sohbet açılır.
- Söz isteyen öğrencinin kartında ✋ ve "Söz verildi" düğmesi görünür. İsteme sırası panelde listelenir.

**Öğrenci**

- Simge menüsüne iki satır gelir: "Söz istiyorum" (işaretlenebilir) ve "Sohbet".
- Öğretmen ilgili anahtarı kapatınca bu satırlar soluk görünür.
- "Sohbet" iki sekmeli bir pencere açar: **Öğretmen** ve **Sınıf**.
  - Kapalı olan sekmede yazı kutusunun yerinde "Öğretmen sohbeti kapattı" yazar.
  - Pencere kapatılabilir.
  - Öğretmenin özel mesajı pencereyi kendiliğinden açar. Sınıf mesajları pencereyi açmaz, menüde sayı olarak görünür.

### Kurallar

- **Öğrenciler birbirine bağlanmaz.** Sınıf mesajı önce öğretmene gider, öğretmen onu herkese iletir. Bu, mevcut yön kuralına uyar ("öğrencinin ekranı sınıfa yalnızca öğretmenin yayını olarak gider").
- **Gönderenin adını öğretmen koyar.** Ad, `devices.json`'daki addır; öğrencinin mesajdaki iddiasına güvenilmez.
- **Mesaj kuralları:**
  - Bir mesaj 1–500 karakterdir.
  - Yalnızca yazdırılabilir karakterler kabul edilir, satır sonu yoktur, baştaki ve sondaki boşluk atılır.
  - Öğretmen bir öğrenciden en çok 2 saniyede bir mesaj kabul eder; fazlası sessizce düşer ve öğrenciye "Biraz bekleyin" dönülür.
- **Saklama:** Mesajlar diske yazılmaz ve audit loguna konmaz; program kapanınca gider.
  - Öğretmen bellekte sınıf sohbetinin son 200 mesajını ve her öğrenciyle son 200 özel mesajı tutar.
  - Yeni bağlanan öğrenciye sınıf sohbetinin son 50 mesajı ve kendi özel sohbetinin son 50 mesajı gider.
- **Kapatma:**
  - Anahtar kapanınca öğrenci o türde mesaj gönderemez; öğretmen gelen mesajı reddeder.
  - Var olan mesajlar okunur kalır.
  - "Söz isteme" kapanınca bütün istekler düşer.
  - Öğretmenin silmesi, mesajı her öğrencinin penceresinden kaldırır.
- **Söz isteğinin düşmesi:**
  - Öğretmen "Söz verildi" deyince düşer.
  - Öğrenci menüden geri alınca düşer.
  - Bağlantı kopunca düşer.
  - Ders bitince düşer.
- **Öğretmenin özel mesajı:** Öğretmen "Öğretmenle sohbet" kapalıyken de öğrenciye yazabilir. O zaman öğrenci yalnızca okur.
- **Öğrenci yazamaz:** Öğrenci kilitliyken klavyesi çalışmadığı için yazamaz; buna ayrıca bir kural eklenmez.

### Protokol (sürüm 8 → 9)

Eski öğrenci yalnızca güncellenebilir (`serveUpdateOnly`).

| Mesaj | Yön | Alanlar |
|---|---|---|
| `ChatSettings` | öğretmen → öğrenci | `hand`, `private`, `class` (bool) |
| `HandRaise` | öğrenci → öğretmen | `up` (bool) |
| `HandDown` | öğretmen → öğrenci | — (söz verildi veya düştü) |
| `ChatSend` | öğrenci → öğretmen | `to` (`teacher` / `class`), `text` |
| `ChatPost` | öğretmen → öğrenci | `id` (uint32), `room` (`private` / `class`), `from` (ad; öğretmen için boş), `mine` (bool), `text`, `at` (Unix ms) |
| `ChatDelete` | öğretmen → öğrenci | `id` |
| `ChatRefused` | öğretmen → öğrenci | `reason` (`closed` / `slow`) |

Bağlanan öğrenciye önce `ChatSettings`, sonra geçmiş (`ChatPost`'lar) gider. Her mesaj `Validate` ile boyut ve içerik bakımından denetlenir.

### Kodun yeri

- `internal/protocol/chat.go`: mesajlar.
- `internal/teacher/chat.go`: anahtarlar, geçmiş, hız sınırı, iletme ve `Service` yöntemleri.
- `internal/student/chat.go`: menü durumu, gelenler ve gönderme kuyruğu.
- Arayüz:
  - Öğrenci: `frontend/src/student/Chat.svelte`; pencere `internal/shell/student.go`'da açılır.
  - Öğretmen: `frontend/src/teacher/ChatPanel.svelte`, sohbet durumu `chat.svelte.ts`.

## Yaklaşımlar

1. **Öğretmen üzerinden iletme (seçilen).** Mevcut TLS oturumu kullanılır; yeni port açılmaz. Öğretmen her mesajı görür ve silebilir.
2. **Öğrenciden öğrenciye doğrudan bağlantı:** Öğrencide port açmayı gerektirir ve kurallara aykırıdır; seçilmedi.
3. **Sohbeti yayın/kare kanalına gömmek:** Kare türlerinin yön kuralını karıştırır; seçilmedi.

## Benim kararlarım (kullanıcı düzeltebilir)

- Öğretmen sınıf mesajını silebilir.
- Öğrenciyi susturmak, dosya veya resim göndermek, mesajları kaydetmek yoktur.
- Hız sınırı 2 saniye, mesaj sınırı 500 karakterdir.
- Öğretmenin özel mesajı öğrencinin penceresini açar.
- Üç anahtar da kapalı başlar ve kapalı olduklarını öğretmen her açılışta görür.

## Gerçek Windows'ta görülecekler

- Renk seçicinin WebView2'deki görünüşü.
- Öğrenci penceresinin kendiliğinden öne gelmesi.
- Simge menüsündeki sayılar.
