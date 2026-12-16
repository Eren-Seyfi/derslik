# Sınıf Yönetim Yazılımı

Okul laboratuvarı için yerel ağda çalışan sınıf yönetimi. Geliştirme Linux'ta, hedef Windows 10/11 amd64. Go + Wails v3.1.0 + Svelte 5. Arayüz metinleri Türkçe, kod adları İngilizce. Modül adı `derslik`, program `sinif.exe`.

**Durum:** Aşama 1-4 kodlandı. Gerçek Windows'ta henüz denenmedi. Aşama 5 (kurulum dosyası) kullanıcının onayını bekliyor.

Her aşamanın sonunda dur; sonrakine yalnızca onayla geç. Ayrıntılar: `docs/superpowers/specs/2026-12-16-asama-1-design.md` (en üstteki "Yapılan hali" bölümü önceliklidir), `docs/superpowers/specs/2026-12-16-asama-3-notlar.md`, `docs/superpowers/specs/2026-12-16-asama-4-notlar.md`.

## Komutlar

```
make dev                  arayüz + Linux geliştirme programı (bin/sinif-dev)
make dev-teacher          öğretmen, veriler .devdata/ogretmen
make dev-pair PC=pc1      eşleştirme ekranı
make dev-student PC=pc1   öğrenci
make test                 go vet + go test -race + arayüz testleri (CGO yalnızca burada ve Linux programında)
make windows              CGO'suz bin/sinif.exe ve Windows'a kopyalanacak bin/kurulum klasörü
make check                test + windows
```

`--role`, `--data-dir`, sahte ekran ve loopback yalnızca `sinifdev` etiketinde açıktır. Windows denemesi: `bin/kurulum` içindeki `Kur.cmd`, o da `scripts/windows-test-setup.ps1` dosyasını açar (UTF-8 BOM'lu kalmalı, yoksa PowerShell 5.1 Türkçe metni bozar).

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
- Ağ taraması ve bağlantı isteği UDP'dir, güvenilmez. Öğrencinin onayı yalnızca kodu gösterir; eşleşme için kodun öğretmene yazılması şarttır.
- Öğretmenin reddi, yalnızca sertifikası o bağlantıda doğrulandıysa geçerlidir (`identity.WatchVerified`).
- Özel anahtar ve `.devdata/` repoya girmez.

## Kararlar

- Öğrenci UDP yayını yapar, öğretmen yanıtlar; öğrencide port açılmaz. Öğretmende UDP 47600, TCP 47601 (oturum), TCP 47602 (eşleştirme, yalnızca "Ağdaki cihazları tara" açıkken).
- Kimlik = Ed25519 sertifikanın SHA-256 parmak izi. Yalnızca TLS 1.3; sertifika tarihi denetlenmez.
- PAKE: `the-sarge/cpace`. İki parmak izine ve TLS oturumuna bağlıdır. Deneme, yanıt gönderilmeden önce hatalı sayılır.
- Yalnızca IPv4 özel ve link-local adresler.
- Öğretmen verisi o bilgisayardaki tüm Windows hesaplarınca ortak kullanılır; anahtar Argon2id ile parolalıdır. Öğrenci anahtarı DPAPI makine kapsamıyla korunur.
- Öğretmen yayını en çok 1280x720, 8 FPS; her kare bir kez kodlanır, aynı baytlar herkese gider. Değişmeyen ekran saniyede bir gönderilir. Öğrenci 10 saniye kare almazsa pencereyi gizler.
- Kare türü yöne bağlıdır: öğrenci yalnızca kendi ekranını, öğretmen yalnızca yayını gönderebilir.
- Izgara 320x180, 1 FPS; büyütülen öğrenci tam çözünürlük, 15 FPS; yalnızca birincil ekran. Wails Windows'ta akış yanıtı veremediği için arayüz her kareyi `/frames/<id>?s=<sıra>` ile ister.

## Bilinen sınırlar

- Öğrenci kendi bilgisayarının anahtarını okuyabilir. Bu anahtar yalnızca o bilgisayar adına öğretmene bağlanmaya yarar; başka bilgisayarı izleme veya kontrol yetkisi vermez.
- Öğretmen bilgisayarındaki standart bir kullanıcı öğretmen dosyalarını silebilir veya bozabilir. Özel anahtarı parolasız okuyamaz.
- Öğrenci programı Görev Yöneticisi'nden kapatabilir; izleme de onunla biter.
- Eşleştirme penceresi öğrencinin oturumunda çalışır. Oturumu ele geçirmiş bir program, yönetici izin verirse o bilgisayarı yanlış öğretmene bağlatabilir.
- Aynı ağdaki biri eşleşmemiş bilgisayarda onay sorusu çıkartabilir; kod yazılmadan eşleşemez.
- Aynı ağdaki biri kod görünürken hatalı denemelerle kodu yeniletebilir. Geciktirir, yetki vermez.
- Aynı ağda çok sayıda sahte yanıt üreten biri öğretmenin bulunmasını geciktirebilir. Yedek yol, eşleştirme penceresinde IP girmektir.
- PAKE kütüphanesinin bağımsız denetimi bulunamadı.
- UAC ve kilit ekranı izlenemez; yönetici yetkili pencereler kontrol edilemez.
- Windows 10'un 2004 öncesi sürümlerinde öğretmen penceresi yayında siyah alan olarak görünür.
- Yayın öğrencinin klavyesini kilitlemez; öğrenci Alt+Tab ile başka programa geçebilir ama görüntü üstte kalır.
