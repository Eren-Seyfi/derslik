# Sınıf Yönetim Yazılımı

Okul laboratuvarı için yerel ağda çalışan sınıf yönetimi. Geliştirme Linux'ta, hedef Windows 10/11 amd64. Go + Wails v3.1.0 + Svelte 5. Arayüz metinleri Türkçe, kod adları İngilizce. Modül adı `derslik`, program `sinif.exe`.

**Durum:** Aşama 1, 2 ve 3 kodlandı. Gerçek Windows'ta henüz denenmedi. Aşama 4 (öğretmen yayını) kullanıcının onayını bekliyor.

Her aşamanın sonunda dur; sonrakine yalnızca onayla geç. Ayrıntılar: `docs/superpowers/specs/2026-12-16-asama-1-design.md` (en üstteki "Yapılan hali" bölümü önceliklidir), `docs/superpowers/specs/2026-12-16-asama-3-notlar.md`.

## Komutlar

```
make dev                  arayüz + Linux geliştirme programı (bin/sinif-dev)
make dev-teacher          öğretmen, veriler .devdata/ogretmen
make dev-pair PC=pc1      eşleştirme ekranı
make dev-student PC=pc1   öğrenci
make test                 go vet + go test -race + arayüz testleri (CGO yalnızca burada ve Linux programında)
make windows              CGO'suz bin/sinif.exe
make check                test + windows
```

`--role`, `--data-dir`, sahte ekran ve loopback yalnızca `sinifdev` etiketinde açıktır. Windows denemesi: `scripts/windows-test-setup.ps1` (UTF-8 BOM'lu kalmalı, yoksa PowerShell 5.1 Türkçe metni bozar).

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
- Parola girilmeden öğretmen hiçbir port açmaz.
- `--pair` yönetici yetkisiyle çalışır: log ve WebView2 verisi dahil her dosyayı yalnızca yöneticinin yazabildiği öğrenci klasörüne yazar, kullanıcı profiline yazmaz.
- Öğretmenin reddi, yalnızca sertifikası o bağlantıda doğrulandıysa geçerlidir (`identity.WatchVerified`).
- Özel anahtar ve `.devdata/` repoya girmez.

## Kararlar

- Öğrenci UDP yayını yapar, öğretmen yanıtlar; öğrencide port açılmaz. Öğretmende UDP 47600, TCP 47601 (oturum), TCP 47602 (eşleştirme, yalnızca "Cihaz ekle" açıkken).
- Kimlik = Ed25519 sertifikanın SHA-256 parmak izi. Yalnızca TLS 1.3; sertifika tarihi denetlenmez.
- PAKE: `the-sarge/cpace`. İki parmak izine ve TLS oturumuna bağlıdır. Deneme, yanıt gönderilmeden önce hatalı sayılır.
- Yalnızca IPv4 özel ve link-local adresler.
- Öğretmen verisi o bilgisayardaki tüm Windows hesaplarınca ortak kullanılır; anahtar Argon2id ile parolalıdır. Öğrenci anahtarı DPAPI makine kapsamıyla korunur.
- Izgara 320x180, 1 FPS; büyütülen öğrenci tam çözünürlük, 15 FPS; yalnızca birincil ekran. Wails Windows'ta akış yanıtı veremediği için arayüz her kareyi `/frames/<id>?s=<sıra>` ile ister.

## Bilinen sınırlar

- Öğrenci kendi bilgisayarının anahtarını okuyabilir. Bu anahtar yalnızca o bilgisayar adına öğretmene bağlanmaya yarar; başka bilgisayarı izleme veya kontrol yetkisi vermez.
- Öğretmen bilgisayarındaki standart bir kullanıcı öğretmen dosyalarını silebilir veya bozabilir. Özel anahtarı parolasız okuyamaz.
- Öğrenci programı Görev Yöneticisi'nden kapatabilir; izleme de onunla biter.
- Aynı ağdaki biri `--pair` açıkken hatalı denemelerle kodu yeniletebilir. Geciktirir, yetki vermez.
- Aynı ağda çok sayıda sahte yanıt üreten biri öğretmenin bulunmasını geciktirebilir. Yedek yol, `--pair` ekranında IP girmektir.
- PAKE kütüphanesinin bağımsız denetimi bulunamadı.
- UAC ve kilit ekranı izlenemez; yönetici yetkili pencereler kontrol edilemez.
- Öğrencinin fare imleci görüntüde yer almaz.
