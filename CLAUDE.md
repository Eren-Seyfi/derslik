# Sınıf Yönetim Yazılımı

Okul laboratuvarı için yerel ağda çalışan sınıf yönetimi. Geliştirme Linux'ta, hedef Windows 10/11 amd64. Go + Wails v3.1.0 + Svelte 5. Arayüz metinleri Türkçe, kod adları İngilizce. Modül adı `derslik`, program `sinif.exe`.

**Durum:** Beş aşama da kodlandı. Aşama 4 ve 5 gerçek Windows'ta henüz denenmedi.

Ayrıntılar: `docs/superpowers/specs/2026-12-16-asama-1-design.md` (en üstteki "Yapılan hali" bölümü önceliklidir), `docs/superpowers/specs/2026-12-16-asama-3-notlar.md`, `docs/superpowers/specs/2026-12-16-asama-4-notlar.md`, `docs/superpowers/specs/2026-12-16-asama-5-notlar.md`. Kullanıcı belgesi: `docs/kurulum.md`.

## Komutlar

```
make dev                  arayüz + Linux geliştirme programı (bin/sinif-dev)
make dev-teacher          öğretmen, veriler .devdata/ogretmen
make dev-pair PC=pc1      eşleştirme ekranı
make dev-student PC=pc1   öğrenci
make test                 go vet + go test -race + arayüz testleri (CGO yalnızca burada ve Linux programında)
make windows              CGO'suz bin/sinif.exe ve Windows'a kopyalanacak tek dosya bin/SinifKurulum.exe
make check                test + windows
```

`--role`, `--data-dir`, sahte ekran ve loopback yalnızca `sinifdev` etiketinde açıktır. WebView2'nin çevrimdışı kurulumu `build/webview2/MicrosoftEdgeWebView2RuntimeInstallerX64.exe` olarak elle konur, repoya girmez; yoksa `make windows` uyarır.

## Kurallar

- Yeni bağımlılık eklemeden önce nedenini söyle ve onay al. Kendi kriptografini yazma.
- Wails v3 API'sini ezberden yazma; modül önbelleğindeki kaynağı oku.
- `student` ve `teacher` birbirini import etmez. Ekran ve girdi yalnızca interface üzerinden kullanılır.
- `InsecureSkipVerify` yalnızca `internal/identity/tls.go` içinde, `VerifyConnection` ile. Bir test bunu denetler.
- PAKE kütüphanesi yalnızca `internal/pairing/pake.go` içinde import edilir.
- Kodun son 4 karakteri ağa, loga, diske veya hash olarak yazılmaz (`Secret` türü).
- Gösterge görünmüyorsa kare üretilmez ve gönderilmez. Gizli izleme, tuş kaydı, antivirüs atlatma, süreç gizleme eklenmez.
- Gösterge "kontrol ediliyor" demeden girdi uygulanmaz. Basılan her tuş, kontrol nasıl biterse bitsin bırakılır. Tuşlar hata mesajında bile loglanmaz.
- Ekran görüntüsü diske yazılmaz. Audit logu yazılamazsa izleme ve kontrol başlamaz.
- Girdi arayüzden `InputQueue` ile, aynı anda tek çağrıyla gider; Wails çağrıları birbirini geçebilir.
- Kareler oturumun context'iyle gönderilir. Yazma sırasında iptal edilen context WebSocket bağlantısını kapatır.
- Yayın penceresi uyarıyı örtebilir: pencereler saniyede bir yeniden sıralanır ve yayın sayfası uyarıyı kendisi de çizer. İkisi de kalmalı.
- Yayın sürerken öğretmen penceresi yakalamadan gizlenir (`OnBroadcast`). Gizlendiği Windows'a sorulur (`Covered`); gizli değilse kare gönderilmez.
- Parola girilmeden öğretmen hiçbir port açmaz.
- Yönetici yetkisiyle hiçbir pencere açılmaz: WebView2 kendi yetkisini düşürüyor ve yalnızca yöneticinin yazabildiği klasörü açamıyor. Eşleştirme penceresi normal öğrenci programındadır; yalnızca `--prepare` (kurulum) ve `--save-pairing` (UAC ile) yönetici yetkisiyle, penceresiz çalışır ve yalnızca öğrenci klasörüne yazar.
- `--save-pairing` verisine güvenilmez: yetkili süreç öğretmenin adını ve parmak izini kendi penceresinde sorar.
- Eşleştirme penceresi kapanınca onay geri alınır: denemeler kesilir, kod yenilenir.
- Güncelleme kimlik, eşleşme ve rol dosyasına dokunmaz. Kurulumdaki her adım yinelenebilir olmalı. Sessiz kipte hiçbir pencere açılmaz.
- Zamanlanmış görev programı `--background` ile açar; bu kopya pencere açmaz ve çalışan kopyayı rahatsız etmez.
- Ağ taraması ve bağlantı isteği UDP'dir, güvenilmez. Öğrencinin onayı yalnızca kodu gösterir; eşleşme için kodun öğretmene yazılması şarttır.
- Öğretmenin reddi, yalnızca sertifikası o bağlantıda doğrulandıysa geçerlidir (`identity.WatchVerified`).
- Özel anahtar ve `.devdata/` repoya girmez.

## Kararlar

- Öğrenci UDP yayını yapar, öğretmen yanıtlar; öğrencide port açılmaz. Öğretmende UDP 47600, TCP 47601 (oturum), TCP 47602 (eşleştirme, yalnızca "Ağdaki cihazları tara" açıkken).
- Kimlik = Ed25519 sertifikanın SHA-256 parmak izi. Yalnızca TLS 1.3; sertifika tarihi denetlenmez.
- PAKE: `the-sarge/cpace`. İki parmak izine ve TLS oturumuna bağlıdır. Deneme, yanıt gönderilmeden önce hatalı sayılır.
- Yalnızca IPv4 özel ve link-local adresler.
- Öğretmen verisi o bilgisayardaki tüm Windows hesaplarınca ortak kullanılır; anahtar Argon2id ile parolalıdır. Öğrenci anahtarı DPAPI makine kapsamıyla korunur.
- Kurulum dosyası NSIS değil, `cmd/setup`. Boş derlemesi `kaldir.exe` olur. Kimlik kurulumda oluşur, `/IMAGE` ile oluşmaz.
- Yedek ayrı parolayla şifreli tek dosyadır (`.sinifyedek`); almak için öğretmen parolası yeniden sorulur.
- Öğretmen yayını en çok 1280x720, 8 FPS; her kare bir kez kodlanır, aynı baytlar herkese gider. Değişmeyen ekran saniyede bir gönderilir. Öğrenci 10 saniye kare almazsa pencereyi gizler.
- Kare türü yöne bağlıdır: öğrenci yalnızca kendi ekranını, öğretmen yalnızca yayını gönderebilir.
- Izgara 320x180, 1 FPS; büyütülen öğrenci tam çözünürlük, 15 FPS; yalnızca birincil ekran. Wails Windows'ta akış yanıtı veremediği için arayüz her kareyi `/frames/<id>?s=<sıra>` ile ister.

## Bilinen sınırlar

- Öğrenci kendi bilgisayarının anahtarını okuyabilir. Bu anahtar yalnızca o bilgisayar adına öğretmene bağlanmaya yarar; başka bilgisayarı izleme veya kontrol yetkisi vermez.
- Öğretmen bilgisayarındaki standart bir kullanıcı öğretmen dosyalarını silebilir veya bozabilir. Özel anahtarı parolasız okuyamaz.
- Öğrenci programı Görev Yöneticisi'nden kapatabilir; izleme de onunla biter. Zamanlanmış görev bir dakika içinde yeniden açar.
- Aynı bilgisayarda iki Windows oturumu birden açıksa (Kullanıcı değiştir) ikinci oturum izlenmeyebilir.
- Aynı yedek iki öğretmen bilgisayarında, aynı imaj iki öğrenci bilgisayarında kimliği çoğaltır; program bunu fark etmez.
- Kurulum dosyası imzalı değildir; Windows SmartScreen uyarır.
- Eşleştirme penceresi öğrencinin oturumunda çalışır. Oturumu ele geçirmiş bir program, yönetici hem UAC'ye hem yetkili soruya evet derse o bilgisayarı yanlış öğretmene bağlatabilir.
- Aynı ağdaki biri eşleşmemiş bilgisayarda onay sorusu çıkartabilir; kod yazılmadan eşleşemez.
- Aynı ağdaki biri kod görünürken hatalı denemelerle kodu yeniletebilir. Geciktirir, yetki vermez.
- Aynı ağda çok sayıda sahte yanıt üreten biri öğretmenin bulunmasını geciktirebilir. Yedek yol, eşleştirme penceresinde IP girmektir.
- PAKE kütüphanesinin bağımsız denetimi bulunamadı.
- UAC ve kilit ekranı izlenemez; yönetici yetkili pencereler kontrol edilemez.
- Windows 10'un 2004 öncesi sürümlerinde öğretmen penceresi yayında siyah alan olarak görünür.
- Yayın öğrencinin klavyesini kilitlemez; öğrenci Alt+Tab ile başka programa geçebilir ama görüntü üstte kalır.
