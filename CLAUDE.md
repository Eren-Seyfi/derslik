# Sınıf Yönetim Yazılımı

Okul laboratuvarı için yerel ağda çalışan sınıf yönetimi. Geliştirme Linux'ta, hedef Windows 10/11 amd64. Go + Wails v3.1.0 + Svelte 5. Arayüz metinleri Türkçe, kod adları İngilizce. Modül adı `derslik`, program `sinif.exe`.

**Durum:** Beş aşama ve sonrasındaki değişiklikler (kodsuz eşleştirme, kırmızı imleç, kendiliğinden ayarlanan yayın kalitesi, klavye ve fare kilidi, dosya gönderme, beyaz tahta, hatırlanan öğretmen parolası, toplu bağlanma, uzaktan güncelleme, GitHub'dan güncelleme, taşınabilir sürümün kaldırılması, kilit örtüsü, tahtada yazı, yakınlaştırma ve dosya, öğrencinin ekranını sınıfa gösterme, tahtayı resimler ve PDF olarak kaydetme, tahtada seçim/döndürme/renk seçici, söz isteme ve sohbet; sürüm 1.1.1, protokol 9) kodlandı. Aşama 4, 5, 0.6–1.0 gerçek Windows'ta henüz denenmedi.

Ayrıntılar: `docs/superpowers/specs/2026-12-16-asama-1-design.md` (en üstteki "Yapılan hali" bölümü önceliklidir), `docs/superpowers/specs/2026-12-16-asama-3-notlar.md`, `docs/superpowers/specs/2026-12-16-asama-4-notlar.md`, `docs/superpowers/specs/2026-12-16-asama-5-notlar.md`, `docs/superpowers/specs/2026-12-19-0.6-notlar.md` (eşleştirme bunlardan sonra değişti, en günceli bu), `docs/superpowers/specs/2026-12-19-0.7-notlar.md` (kilit), `docs/superpowers/specs/2026-12-19-0.8-notlar.md` (dosya gönderme), `docs/superpowers/specs/2026-12-19-0.9-notlar.md` (beyaz tahta), `docs/superpowers/specs/2026-12-22-0.10-notlar.md` (uzaktan güncelleme), `docs/superpowers/specs/2026-12-22-0.11-notlar.md` (GitHub'dan güncelleme), `docs/superpowers/specs/2026-12-22-bilgi-ve-dagitim-notlar.md` (kontrol zamanları, sürüm notları, dosya adları), `docs/superpowers/specs/2026-12-25-1.0-notlar.md` (kilit örtüsü, tahta yazı/yakınlaştırma/dosya, sınıfa gösterme), `docs/superpowers/specs/2026-12-26-tahta-disa-aktarma-design.md` (tahtayı resimler ve PDF olarak kaydetme), `docs/superpowers/specs/2026-12-26-tahta-ve-sohbet-design.md` (tahtada seçim ve döndürme, söz isteme ve sohbet). Kullanıcı belgesi: `docs/kurulum.md`.

## Komutlar

```
make build|test|dev [linux] [windows] [macos]   boşluk veya virgülle birden çok platform
make dev                  arayüz + Linux deneme programı (bin/Sinif-<v>-linux-<mimari>-deneme), açmadan
make dev linux            derler, öğretmen ve öğrenciyi birlikte açar
make dev-teacher          öğretmen, veriler .devdata/ogretmen
make dev-pair PC=pc1      eşleştirme ekranı
make dev-student PC=pc1   öğrenci
make test                 go vet + go test -race + arayüz testleri (CGO yalnızca burada ve Linux programında)
make test windows         Windows testleri Wine'da (.devdata/wine), yaklaşık 2,5 dakika
make build windows        bin/Sinif-Kurulum-<v>-windows-amd64.exe (tek dağıtım dosyası, rolü kurulum sorar), CGO'suz; her derleme bin/'deki başka sürümlerin dosyalarını siler
make windows | kurulum    make build windows ile aynı
make check                test + build windows
make yayin-anahtari       güncellemeleri imzalayan anahtar (bir kez; ~/.config/sinif/yayin-anahtari, build/yayin.pub)
make yayinla NOT="…"      bin/update/'in tamamını GitHub Release yapar (production, gh); çok satırlı not için NOT_DOSYA=notlar.md
make update               bin/update/ = GitHub'a gidenler (Wails updater standardı): WebView2'siz kurulum, Sinif-<v>.sinifguncelleme (adı donmuş), SHA256SUMS, manifest.json; wails3 updater verify ile denetlenir
```

`build`, `test` ve `dev`'den sonraki kelimeler platformdur, hedef değil. `make dev windows` hep `development` kipinde `bin/gelistirme/` altına bir kurulum dosyası derler; Windows'ta kurularak denenir. macOS programı (`bin/Sinif-<v>-macos-<mimari>-deneme`) Wails'in deneysel `purego` arka ucuyla Linux'ta derlenir, Mac'te hiç denenmedi. Linux ve macOS derlemeleri yalnızca deneme içindir, hep `sinifdev` etiketlidir, GitHub'a konmaz. Güncellemenin içindeki kurulumun adı `SinifKurulum.exe` kalır (`setup.InstallerName`). Wine dosya sahibini saklamadığı için `TestRemovedStudentIsRejected` orada atlanır.

Windows derlemelerinin kipi `.env`'deki `BUILD_MODE`'dur (`production` varsayılan, `development`; örnek `.env.example`, `.env` repoya girmez). `development` öğrenci simgesinin menüsüne "Kapat" ekler ve öğretmen programı `config.DevPassword`'ü ("gelistirme") kendisi girer, giriş ekranında gösterir (`ServerConfig.DevPassword`, `Service.DevLogin`); yollar aynıdır. Öğretmen paketi kipi bilmez, parolayı kabuk verir. Okullara dağıtılan derleme `production` olmalı. `--role`, `--data-dir`, sahte ekran ve loopback yalnızca `sinifdev` etiketinde açıktır. `server` etiketi yalnızca tarayıcıda denemek içindir; bu kipte Wails `ApplicationStarted` göndermez (`internal/shell/started_server.go`). WebView2'nin çevrimdışı kurulumu `build/webview2/MicrosoftEdgeWebView2RuntimeInstallerX64.exe` olarak elle konur, repoya girmez; yoksa kurulum derlenirken uyarılır.

## Kurallar

- Yeni bağımlılık eklemeden önce nedenini söyle ve onay al. Kendi kriptografini yazma.
- Wails v3 API'sini ezberden yazma; modül önbelleğindeki kaynağı oku.
- `student` ve `teacher` birbirini import etmez. Ekran ve girdi yalnızca interface üzerinden kullanılır.
- `InsecureSkipVerify` yalnızca `internal/identity/tls.go` içinde, `VerifyConnection` ile. Bir test bunu denetler.
- Gösterge görünmüyorsa kare üretilmez ve gönderilmez. Gizli izleme, tuş kaydı, antivirüs atlatma, süreç gizleme eklenmez.
- Kilit uyarısı çizildiğini bildirmeden girdi tutulmaz (`LockPage.Shown`). Tuş ve düğme bırakmaları kilitte de geçer; öğretmenin gönderdiği girdi yalnızca kontrol sürerken geçer. Kilit; açma, ders sonu, program kapanışı ve bağlantı kopmasıyla biter. Yayın sürerken ekran kilidi şerit olur.
- Kontrol hangi yoldan biterse bitsin öğretmen girdisinin kilitten geçişi kaldırılır (`AllowTeacher(false)`).
- Tek istisna güncellemedir: öğrenci, öğretmenin gönderdiği `.sinifguncelleme` dosyasını yayın anahtarıyla doğrulayıp `student\gelen-guncelleme`'ye koyar; yalnızca `SinifGuncelle` görevi (SYSTEM) onu yönetici klasörüne (`guncelleme`) kopyalar, kopyayı `release.Verify` ve `release.Check` (daha yeni sürüm, aynı kip) ile yeniden denetler ve içindeki `SinifKurulum.exe /S /RESULT=` çalıştırır (`setup.Stage`). Öğrencinin kendisi hiçbir dosyayı çalıştırmaz. Öğretmen de kendini aynı görevle kurar (`teacher\gelen-guncelleme`, sonuç `ProgramData\Sinif\son-guncelleme.json`); kurulum `/AC` ile `SinifAc` görevini (Users, en düşük yetki) çalıştırıp programı yeniden açar. `SinifAc` öğretmen programını her oturum açılışında da açar; öğrencininkinin aksine tekrar etmez, kapatılan program kapalı kalır. Otomatik kip ve görev hatası UAC açmaz; UAC yedeği yalnızca düğmeyle.
- Tek internet bağlantısı: öğretmen programı açılışta ve 6 saatte bir (`RunChecks`) `config.UpdateRepo`'nun son GitHub Release'ine HTTPS ile bakar ve dosyayı indirir; açıkken bulunan sürüm yalnızca haber verilir, otomatik kurulum yalnızca açılışta. Sürüm notu en çok 8 KiB (`internal/online`, `teacher/online.go`); arayüz yalnızca başlık, madde, kalın, kod ve tabloyu tanır (`teacher/notes.ts`), sonucu düz metin olarak basar, HTML'e çevirmez, bağlantı açmaz. İstekte sürüm dışında bilgi yok; öğrenci internete çıkmaz. İndirilen dosya yalnızca yayın anahtarıyla doğrulanıp başlıktaki sürüm varlık adıyla aynıysa saklanır. `sinifdev` bakmaz. **Otomatik güncelleme** `teacher\ayarlar.json`'dadır, kapalı başlar.
- Güncelleme mesajları (`UpdateOffer`, `UpdateChunk`, `UpdateEnd`, `UpdateCancel`, `UpdateRequest`, `UpdateResult`) ve `Hello`/`Welcome` dondurulmuştur: başka protokoldeki öğrenci yalnızca güncellenebilir (`serveUpdateOnly`, `updateOnly`). Ders, yayın, kilit veya dosya gönderimi sürerken güncelleme gönderilmez. Öğretmen yalnızca kendi sürümündeki dosyayı dağıtır; öğrencinin bildirdiği başarısızlıktan sonra kendiliğinden yeniden denemez. Welcome yazılmadan güncelleme gönderilmez (`session.welcomed`).
- Gelen dosyalar yalnızca öğrencinin `Belgeler\Sınıf` klasörüne, önce `.gelen-…` geçici klasörüne `os.Root` ile ve `O_EXCL` ile yazılır, eksiksizse taşınır. Hiçbir dosya açılmaz, çalıştırılmaz. Yol `protocol.ValidPath` ile Windows kurallarına göre denetlenir. Dosya yalnızca öğretmenden öğrenciye gider.
- Dosya gönderimi oturumun context'iyle yazılır; durdurma parçalar arasında denetlenir.
- Gösterge "kontrol ediliyor" demeden girdi uygulanmaz. Basılan her tuş, kontrol nasıl biterse bitsin bırakılır. Tuşlar hata mesajında bile loglanmaz.
- Ekran görüntüsü diske yazılmaz. Audit logu yazılamazsa izleme ve kontrol başlamaz.
- Girdi arayüzden `InputQueue` ile, aynı anda tek çağrıyla gider; Wails çağrıları birbirini geçebilir.
- Kareler oturumun context'iyle gönderilir. Yazma sırasında iptal edilen context WebSocket bağlantısını kapatır.
- Yayın penceresi uyarıyı örtebilir: pencereler saniyede bir yeniden sıralanır ve yayın sayfası uyarıyı kendisi de çizer. İkisi de kalmalı.
- Sınıfa gösterme: öğrencinin göstergesi "sınıfa gösteriliyor" demeden (`PresentShown`, `student/present.go`) ve kayıt yazılmadan hiçbir karesi başka öğrenciye gitmez; yalnızca öğrencinin saatine göre uyarıdan sonra çekilen kareler gider (`PresentShown.Since`); onay beklenirken durdurulan gösterim sonradan başlamaz. Gösterilen öğrenci yayını ve kilidi almaz (`broadcast.audience`, `sendLock`). Gösterim o öğrencinin izlemesi bitince biter. Öğrencinin isteği (`PresentRequest`) yalnızca karta bir soru koyar.
- Sohbet ve söz isteme (`teacher/chat.go`, `student/chat.go`): öğrenciler birbirine bağlanmaz; sınıf mesajını öğretmen, kendi `devices.json`'ındaki adla iletir (öğretmen mesajı `ChatPost.Teacher`, ad hiçbir zaman boş değil). Üç anahtar (`ChatSettings`) kapalı başlar; kapalıyken gelen mesaj reddedilir. Öğrenci başına 2 saniyede bir mesaj, en çok 500 karakter. Mesajlar diske ve audit loguna yazılmaz. Özel mesaj yeni bağlantıya yeniden gönderilmez (öğrencinin bildirdiği ad kimlik değildir); yalnızca öğretmen saklar, bağlı olmayana özel yazılmaz. Bağlanana sınıfın son 40 mesajı gider (oturum kuyruğu bu yüzden 128); ders başlarken ve bitince öğretmen sınıf geçmişini siler. Öğretmen mesajı öğrencide çizilen bir rozetle çıkar (adla taklit edilemez); öğretmene benzeyen ad ayrıca "(öğrenci)" alır (`senderName`, yalnızca ek önlem). Protokol 9 yayında: yeni mesaj türü eklemek eski öğrencinin bağlantısını keser.
- Beyaz tahta yayını ekranı yakalamaz, yalnızca `SetBoard` ile gelen PNG'yi gönderir; öğretmen penceresi gizlenmez. Tahta ve ekran yayını birbirinin yerini alır.
- Yayın sürerken öğretmen penceresi yakalamadan gizlenir (`OnBroadcast`). Gizlendiği Windows'a sorulur (`Covered`); gizli değilse kare gönderilmez.
- Parola o Windows kullanıcısınca bir kez girilmeden öğretmen hiçbir port açmaz (kullanıcının geçici isteği; tam sürümde parola geri gelecek). Sonra kimlik o kullanıcının kendi klasöründe (`%LOCALAPPDATA%\Sinif\hatirlanan`, `ServerConfig.RememberDir`) DPAPI kullanıcı kapsamıyla tutulur. Paylaşılan öğretmen klasörüne konmaz: Windows çözerken kapsamı denetlemez, başkası makine kapsamlı sahte dosya koyabilir. Kopya DPAPI'ye ek girdiyle kasaya ve paylaşılan `remember.gen` kuşağına bağlıdır: yeni parola, yedekten dönüş ve "Oturumu kapat" (`Service.Lock`, kuşağı yeniler) herkesin kopyasını geçersiz kılar. Kaldırma, öğretmen dosyalarını saklarken kuşağı siler (`setup.removals`).
- Yönetici yetkisiyle hiçbir pencere açılmaz: WebView2 kendi yetkisini düşürüyor ve yalnızca yöneticinin yazabildiği klasörü açamıyor. Eşleştirme penceresi normal öğrenci programındadır; yalnızca `--prepare` (kurulum), `--save-pairing` (UAC ile) ve `--apply-update` (SYSTEM görevi) yönetici yetkisiyle, penceresiz çalışır; hatası mesaj kutusu açmaz (`shell.quiet`).
- `--save-pairing` verisine güvenilmez: yetkili süreç öğretmenin adını ve parmak izini kendi penceresinde sorar.
- Eşleştirme penceresi kapanınca onay geri alınır. Kapatmak veya reddetmek o bilgisayara yeniden sorulmayı 30 saniyeden 16 dakikaya kadar katlanarak geciktirir; pencereyi kullanıcının açması bunu sıfırlar.
- Güncelleme kimlik, eşleşme ve rol dosyasına dokunmaz. Kurulumdaki her adım yinelenebilir olmalı. Sessiz kipte hiçbir pencere açılmaz.
- Zamanlanmış görev programı `--background` ile açar; bu kopya pencere açmaz ve çalışan kopyayı rahatsız etmez.
- Ağ taraması ve bağlantı isteği UDP'dir, güvenilmez. Eşleşmenin tek denetimi öğrencinin onayıdır (kullanıcı kodu istemedi). Onaydan sonra TLS yalnızca istekteki parmak izine bağlanır ve öğretmen yalnızca kendi istediği parmak izini kabul eder. İlk öğretmen yöneticisiz `student/onay/pairing.json`'a yazılır ve değiştirilemez; başka öğretmene geçmek UAC ve yetkili soru ister.
- Öğretmenin reddi, yalnızca sertifikası o bağlantıda doğrulandıysa geçerlidir (`identity.WatchVerified`).
- Özel anahtar ve `.devdata/` repoya girmez.

## Kararlar

- Öğrenci UDP yayını yapar, öğretmen yanıtlar; öğrencide port açılmaz. Öğretmende UDP 47600, TCP 47601 (oturum), TCP 47602 (eşleştirme, yalnızca "Ağı tara" veya "Cihaz ekle" penceresi açıkken).
- Kimlik = Ed25519 sertifikanın SHA-256 parmak izi. Yalnızca TLS 1.3; sertifika tarihi denetlenmez.
- Yalnızca IPv4 özel ve link-local adresler.
- Öğretmen verisi o bilgisayardaki tüm Windows hesaplarınca ortak kullanılır; anahtar Argon2id ile parolalıdır. Öğrenci anahtarı DPAPI makine kapsamıyla korunur.
- Güncellemeler öğretmen anahtarından ayrı bir Ed25519ph yayın anahtarıyla imzalanır; açık yarısı `build/yayin.pub`'dan `-ldflags` ile gömülür, özel yarısı repoya girmez. Dosya: `SINIFGUN` + başlık JSON + kurulum + imza (`internal/release`). Yayında ayrıca `SHA256SUMS` ve aynı anahtarla imzalı Wails Update Manifest (`manifest.json`, ed25519ph/sha512, sürüme bağlı tam adresler; `release.MakeManifest`) vardır; programlar onları okumaz, güncellemeyi adıyla bulur. Wails'in `pkg/updater`'ı kullanılmaz: çalışan exe'yi yerinde değiştirir, Program Files'a standart kullanıcı yazamaz ve öğrenci internete çıkmaz.
- Kurulum dosyası NSIS değil, `cmd/setup`. Boş derlemesi `kaldir.exe` olur. Kimlik kurulumda oluşur, `/IMAGE` ile oluşmaz.
- Yedek ayrı parolayla şifreli tek dosyadır (`.sinifyedek`); almak için öğretmen parolası yeniden sorulur.
- Öğretmen yayını tam çözünürlük (en çok 2560x1440), 8 FPS; her kare bir kez kodlanır, aynı baytlar herkese gider. Yazı gibi ekranlar PNG, fotoğraf/video JPEG; ağ yetişmezse kalite kendiliğinden düşer (`teacher/quality.go`), duran ekran keskinleştirilir. Değişmeyen ekranda yalnızca `BroadcastAlive` gider. Öğretmenin imleci karelere kırmızı çizilir; kontrol sırasında öğrencinin sistem imleçleri kırmızıya döner ve sonunda geri yüklenir (`internal/cursor`). Öğrenci 10 saniye kare almazsa pencereyi gizler.
- Kare türü yöne bağlıdır: öğrenci yalnızca kendi ekranını, öğretmen yalnızca yayını gönderebilir. Öğrencinin ekranı sınıfa yalnızca öğretmenin yayını olarak gider (`teacher/present.go`): öğretmen o öğrencinin izleme karesini çözüp yeniden kodlar; öğrenciler birbirine bağlanmaz.
- Izgara 320x180, 1 FPS; büyütülen öğrenci tam çözünürlük, 15 FPS; yalnızca birincil ekran. Wails Windows'ta akış yanıtı veremediği için arayüz her kareyi `/frames/<id>?s=<sıra>` ile ister.

- Taşınabilir sürüm (`Sinif-Ogretmen/Ogrenci-…exe`, `config.PortableRole`) 0.12'de kaldırıldı; tek dağıtım dosyası kurulumdur ve rolü o sorar. Eski taşınabilir kopyalar kurulu bilgisayarda (`ProgramData\Sinif\role.json`) açılmaz. Geçiş: öğretmen yedekten, öğrenci yeniden eşleştirilir (`docs/kurulum.md`).

- Öğrenci kendini oturumdaki kullanıcının adıyla tanıtır (`shell.studentName`: etki alanı görünen adı, yerel hesabın tam adı, yoksa hesap adı); bilgisayar adı gösterilmez. Öğretmen son adı, IP'yi ve son görülme zamanını `devices.json`'da tutar. Öğretmenin değiştirmediği ad, öğrencinin adını izler.

## Bilinen sınırlar

- Öğrenci kendi bilgisayarının anahtarını okuyabilir. Bu anahtar yalnızca o bilgisayar adına öğretmene bağlanmaya yarar; başka bilgisayarı izleme veya kontrol yetkisi vermez.
- Öğretmen bilgisayarındaki standart bir kullanıcı öğretmen dosyalarını silebilir veya bozabilir. Parola hatırlandığı için parolayı bir kez girmiş Windows hesabıyla öğretmen programını açan herkes sınıfı yönetebilir ve o hesap özel anahtarı okuyabilir. Başka hesaplara parola sorulur. Oturum kapatılınca yalnızca parolayla açılır.
- Öğrenci programı Görev Yöneticisi'nden kapatabilir; izleme de onunla biter. Zamanlanmış görev bir dakika içinde yeniden açar.
- Aynı bilgisayarda iki Windows oturumu birden açıksa (Kullanıcı değiştir) ikinci oturum izlenmeyebilir.
- Aynı yedek iki öğretmen bilgisayarında, aynı imaj iki öğrenci bilgisayarında kimliği çoğaltır; program bunu fark etmez.
- Kurulum dosyası ve program imzalı değildir; Windows SmartScreen uyarır. Defender kurulu `sinif.exe`'yi `Trojan:Win32/Wacatac.B!ml` (tahmin) diye silebilir. Çözüm Microsoft'a bildirim, ileride kod imzası; okulun yöneticisi kendi kararıyla dosya dışlaması ekleyebilir (`docs/kurulum.md`). Program dışlama eklemez, tespiti atlatmaz. Sürüm bilgisi `build/info.json` ve `build/kurulum.json`'dadır, sürümü `config.Version`'la aynı olmalı (`TestVersionInfoFiles`).
- Eşleştirme penceresi öğrencinin oturumunda çalışır. Oturumu ele geçirmiş bir program, yönetici hem UAC'ye hem yetkili soruya evet derse o bilgisayarı yanlış öğretmene bağlatabilir.
- Aynı ağdaki biri öğretmen adıyla bağlantı isteği gönderebilir. Öğrenci onaylarsa o kişi bu bilgisayarı izleyebilir; tek koruma, sorudaki ad ve parmak izine bakmaktır. Eşleşmiş bilgisayarda bile soru çıkabilir.
- İlk öğretmen kaydı yöneticisiz yazılır (`student/onay`). O bilgisayardaki standart bir kullanıcı, onay sorusu olmadan da bu dosyayı kendi seçtiği öğretmenle oluşturabilir; dosyayı yazarken açık tuttuğu tanıtıcıyla sonradan değiştirebilir. Bu, onay sorusuna "Onayla" demekten fazla yetki vermez. Yöneticinin yazdığı kayıt her zaman önce gelir.
- Öğretmen, taramada listelenen satırın gerçekten o öğrenci bilgisayarı olduğunu doğrulayamaz. Aynı ağdaki biri başka bir bilgisayarın adıyla görünebilir ve "Bağlan"a basılırsa listeye kendi bilgisayarını ekletebilir. Bunu yapan, yayını görebilir ve izlenen ekran olarak kendi ekranını gösterebilir; başka bir öğrenci bilgisayarına erişemez. TLS, öğretmenin tıkladığı satırdaki parmak izine bağlıdır; IP ile eklemede kaynak adres de denetlenir.
- Aynı ağda çok sayıda sahte yanıt üreten biri öğretmenin bulunmasını geciktirebilir. Yedek yol, eşleştirme penceresinde IP girmektir.
- UAC ve kilit ekranı izlenemez; yönetici yetkili pencereler kontrol edilemez.
- Gelen dosyalar Windows Defender dışında denetlenmez ve "internetten geldi" işareti taşımaz; öğrenci gelen bir programı açarsa SmartScreen uyarmaz. Öğrenci gönderimi reddedemez.
- Kilit Ctrl+Alt+Del'i ve yönetici yetkili pencerelere giden girdiyi tutamaz, yalnızca birincil ekranı kaplar. Hassas dokunmatik yüzeyin kaydırması kancaya uğramaz; onu kilit sürerken birincil ekranı kaplayan, alfası 1 olan örtü penceresi (`input/cover_windows.go`) tutar. Öğretmen kontrol ederken örtü gizlenir, o sırada öğrencinin kaydırması geçebilir. Öğrenci programı Görev Yöneticisi'nden kapatırsa kilit de biter.
- Windows 10'un 2004 öncesi sürümlerinde öğretmen penceresi yayında siyah alan olarak görünür.
- Beyaz tahtanın kaydedilmeyen sayfaları öğretmen programı kapanınca gider. Tahta dosyası (`.siniftahta`, `teacher/boardfile.go`) düz JSON'dur, şifreli değildir; açılırken her öğe `readBoardFile` ile denetlenir, resimler yalnızca `data:image/…` olabilir. Sayfalar resim ve PDF olarak da kaydedilir (`teacher/boardexport.go`); PDF'i kendi küçük yazıcımız yapar (`teacher/boardpdf.go`, her sayfa tek resim, yazı seçilemez).
- Yayın öğrencinin klavyesini kilitlemez; öğrenci Alt+Tab ile başka programa geçebilir ama görüntü üstte kalır.
- GitHub, okulun IP adresini ve öğretmen programının sürümünü görür. Windows'un vekil sunucu ayarı okunmaz, yalnızca `HTTPS_PROXY`. Öğretmen bilgisayarında iki oturum açıksa güncellemeden sonra program ikisinde de açılabilir. 0.10 GitHub'a bakmaz; 0.11'e bir kez dosyayla geçilir.
- Yayın anahtarı kaybolursa uzaktan güncelleme biter; yeni anahtarlı sürüm her bilgisayara elle kurulur. Anahtarı ele geçiren, bütün öğrenci bilgisayarlarında yönetici olarak program çalıştırabilir.
- 0.9.4 ve öncesi uzaktan güncellenemez; 0.10'a bir kez elle geçilir.
