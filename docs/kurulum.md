# Sınıf: kurulum belgesi

Bu belge, programı okul bilgisayarlarına kuran kişi içindir. Windows 10 veya 11 (64 bit) ve yönetici hesabı gerekir. İnternet gerekmez.

## İlk kurulum

Önce öğretmen bilgisayarını, sonra öğrenci bilgisayarlarını kurun. Hepsinde aynı dosya kullanılır: `Sinif-Kurulum-<sürüm>-windows-amd64.exe` (ör. `Sinif-Kurulum-1.1.1-windows-amd64.exe`). Dosyalar [GitHub'daki son sürüm sayfasındadır](https://github.com/Eren-Seyfi/derslik/releases/latest). İndirilen dosyanın bozulmadığını görmek için komut isteminde `certutil -hashfile <dosya> SHA256` yazıp çıkan değeri sürümdeki `SHA256SUMS` dosyasındakiyle karşılaştırın.

1. Dosyaya çift tıklayın ve Windows izin isteyince **Evet** deyin. Windows "kişisel bilgisayarınızı korudu" derse **Ek bilgi**, sonra **Yine de çalıştır**a basın. Program imzalı olmadığı için bu uyarı çıkar. Kurulumdan sonra Windows Defender programı silerse bkz. [Windows Defender programı silerse](#windows-defender-programı-silerse).
2. **Öğretmen bilgisayarı** veya **Öğrenci bilgisayarı**nı seçin.
3. Öğretmen bilgisayarında program açılınca bir parola belirleyin. Bu parola unutulursa ve yedek yoksa bütün öğrenci bilgisayarlarının yeniden eşleştirilmesi gerekir. Parolayı giren Windows hesabı için program sonraki açılışlarda parola sormaz; o hesapla öğretmen programını açan herkes sınıfı yönetebilir. Başka bir Windows hesabıyla açılınca parola bir kez sorulur. Parolanın yeniden sorulması için programdaki **Oturumu kapat**a basın.

Öğrenci programı bundan sonra her oturum açıldığında kendiliğinden başlar. Kapatılırsa en geç bir dakika içinde yeniden açılır. Penceresi yoktur; saatin yanındaki simgesi Windows'un gizli simgeleri (**^**) arasında olabilir.

Öğretmen programı da her oturum açıldığında kendiliğinden açılır. Kapatılırsa yeniden açılmaz; masaüstündeki **Sınıf** kısayoluyla açılır.

## Eşleştirme

Her öğrenci bilgisayarı bir kez eşleştirilir. İki bilgisayar aynı ağda olmalıdır. Kod yazmak gerekmez.

1. Öğretmen bilgisayarında **Ağı tara**ya basın. Ağda öğrenci programı çalışan bütün bilgisayarlar listelenir.
2. Bağlanacak bilgisayarları işaretleyin ve **Seçilenlere bağlan**a basın. Tablonun başındaki kutu, görünen bütün bilgisayarları seçer. **Yeni** sekmesi listenizde olmayanları, **Listede** sekmesi eklenmiş olanları gösterir; arama kutusu ada veya IP adresine göre süzer. Pencerenin üstünde kaç bilgisayarın eklendiği ve kaçının onay beklediği yazar.
3. Her öğrenci bilgisayarında "… bağlanmak istiyor" sorusu çıkar. Öğretmenin adını denetleyip **Onayla**ya basın.

Listede çıkmayan bir bilgisayar için **Cihaz ekle**ye basın, öğrenci bilgisayarının IP adresini yazın ve **Bağlantı isteği gönder**e basın. Soru yine öğrenci bilgisayarında çıkar. IP adresini öğrenci bilgisayarında `ipconfig` komutu gösterir.

Öğrenci bilgisayarı zaten aynı öğretmene bağlıysa soru bunu söyler; onaylamak bilgisayarı öğretmenin listesine yeniden ekler. Başka bir öğretmene bağlıysa, onaydan sonra Windows yönetici izni ister ve öğretmenin adıyla parmak izini ayrıca sorar. Parmak izini öğretmen bilgisayarındaki **Ağı tara** penceresinin altında yazanla karşılaştırın.

**Reddet**e basılırsa veya soru yanıtsız kalırsa o bilgisayara bir süre yeniden sorulamaz. Öğrenci bilgisayarında Başlat menüsünden **Öğretmenle eşleştir**i açmak bu bekleme süresini kaldırır. Öğretmen bilgisayarı listede hiç çıkmıyorsa aynı pencerede **Öğretmen bulunamıyorsa**ya basıp öğretmen bilgisayarının IP adresini yazın.

Listede ve kartta öğrenci bilgisayarında oturum açmış kullanıcının adı görünür (Ayarlar > Hesaplar > Bilgileriniz'deki ad). Kartın altındaki kalem düğmesiyle karta başka bir ad verebilir, IP adresini, son görülme zamanını ve parmak izini görebilir, cihazı silebilirsiniz. "Çevrimdışı", bilgisayarın kapalı olduğunu ya da öğrenci programının açık olmadığını gösterir.

Öğretmen ve öğrenci bilgisayarları aynı sürümde olmalıdır. Sürümü farklı bilgisayarlar listede "sürümü farklı" diye görünür ve bağlanamaz.

## Klavye ve fare kilidi

Öğretmen programının üstünde iki düğme vardır:

- **Ekranları kilitle**: öğrencilerin ekranını "Lütfen öğretmeni dinleyin" yazısı kaplar, klavye ve fare çalışmaz.
- **Klavye ve fareyi kilitle**: öğrenciler ekranlarını görmeye devam eder, klavye ve fare çalışmaz. Altta bunu söyleyen bir şerit çıkar.

**Kilidi aç** ikisini de kaldırır. Dersi bitirmek, öğretmen programını kapatmak veya bağlantının kopması da kilidi kaldırır. Ekranınızı yayınlarken ekran kilidi yayını örtmez, yalnızca klavye ve fareyi tutar. Bir öğrenciyi kontrol ederken siz o bilgisayarı kullanabilirsiniz, öğrenci kullanamaz. Kilit yokken kontrol ederseniz fareyi hanginiz oynatırsa imleç onu izler.

Kontrol sırasında öğrencinin ekranında görülen kırmızı ok, o bilgisayarın kendi imlecidir; bir bilgisayarda tek imleç olur. Siz fareyi oynattığınızda bu ok sizin elinizle hareket eder.

Kilit yalnızca birincil ekranı kaplar. Klavye ve fare kilidinde birincil ekranın üstüne görünmez bir örtü gelir; dizüstü dokunmatik yüzeyle iki parmak kaydırma, dokunmatik ekran ve kalem de böylece arkadaki programlara ulaşmaz. Siz kilitli bir bilgisayarı kontrol ederken örtü kalkar; o sırada öğrencinin dokunmatik yüzeyle kaydırması geçebilir. Ctrl+Alt+Del her zaman çalışır. Kilitlenemeyen bilgisayarın kartında "Kilitlenemedi" yazar.

## Dosya gönderme

Öğretmen programında **Dosya gönder**e basın. **Dosya seç…** ile bir ya da birkaç dosya, **Klasör seç…** ile bir klasör ekleyin; ikisini birden eklemek için düğmelere sırayla basın. **… öğrenciye gönder**e basınca dosyalar o an bağlı bütün öğrenci bilgisayarlarına gider. Zip, resim, belge, video gibi her türlü dosya ve klasör gönderilebilir; bir seferde en çok 10.000 öğe ve 16 GB.

Dosyalar öğrencinin **Belgeler › Sınıf** klasörüne kaydedilir. Öğrencinin ekranının sağ altında bir pencere çıkar; gönderim bitince **Klasörü aç** ile klasörü açabilir. Hiçbir dosya kendiliğinden açılmaz ya da çalıştırılmaz. Öğrencide aynı adlı bir dosya varsa silinmez, yenisi "Ödev (2).docx" gibi bir adla kaydedilir.

Gönderim sürerken kartlarda yüzde görünür. Kart "Dosya alınamadı" diyorsa nedeni yanında yazar: diskte yer yoksa öğrenci bilgisayarında yer açın, bağlantı koptuysa yeniden gönderin. **Gönderimi durdur**, yarım kalan dosyaları öğrencilerden siler. Gönderim başladıktan sonra bağlanan bilgisayar dosyaları almaz.

Gönderim, ekran yayınıyla aynı ağı kullanır; büyük bir dosya giderken yayın kalitesi bir süre düşebilir.

## Beyaz tahta

Öğretmen programında **Beyaz tahta**ya basın. Üstteki çubukta kalem, fosforlu kalem, silgi, yazı ve taşıma araçları, altı renk ve üç kalınlık vardır. **Yazı** aracıyla tahtaya tıklayıp yazın; Enter yazıyı koyar, Shift+Enter yeni satıra geçer, Esc vazgeçer. Yazının boyu seçili kalınlığa göredir; var olan bir yazıya yazı aracıyla tıklayınca düzeltebilirsiniz. **Resim ekle** ile bilgisayardan bir resim (PNG, JPEG, GIF, WebP, BMP) koyabilirsiniz. **Taşı** aracıyla bir yazıya, çizgiye ya da resme tıklayınca kesik çizgili bir çerçeveyle seçilir; sürükleyerek taşıyın, altında çıkan **Sil** ile ya da Delete tuşuyla silin. Resmi ve yazıyı köşesindeki kareyle büyütüp küçültün. Seçili yazının altında **A−** ve **A+** yazıyı küçültüp büyütür; üstündeki yuvarlak tutamacı çevirerek yazıyı döndürün (Shift basılıyken 15 derecelik adımlarla döner, tutamaç seçiliyken sol ve sağ ok da döndürür). **0°** yazıyı düzeltir. Renklerin sonundaki **+** istediğiniz rengi seçtirir; seçtiğiniz son dört renk hazır renklerin yanında durur. Seçili bir yazı varken bir renge basmak yazının rengini değiştirir. **Sayfayı temizle** ve **Sayfayı sil** onay sormaz; birkaç saniye çıkan **Geri al** ile sayfa geri gelir.

Ctrl ile fare tekerleği, dokunmatik yüzeyde iki parmağı açıp kapamak ya da alttaki **−** ve **+** düğmeleri tahtayı yalnızca sizin ekranınızda yakınlaştırır; öğrenciler her zaman bütün sayfayı görür. Yüzdeye basmak ya da Ctrl+0 tahtayı pencereye sığdırır.

**Tahtayı kaydet** (Ctrl+S) bütün sayfaları `.siniftahta` dosyasına kaydeder; **Tahta aç** (Ctrl+O) onu geri getirir. Tahta boşsa açılan sayfalar onun yerine geçer, çizim varsa sona eklenir; hiçbir çizim kaybolmaz. **Resim olarak kaydet** açık sayfayı PNG resmi yapar. **Tümünü resim olarak kaydet** her sayfayı seçtiğiniz klasöre `Tahta-<tarih>-sayfa-1.png`, `…-sayfa-2.png` diye ayrı resim olarak kaydeder; aynı adda dosya varsa önce sorar. **PDF olarak kaydet** bütün sayfaları tek bir PDF belgesine koyar; Sınıf kurulu olmayan bilgisayarlarda da açılır, yazdırılabilir. PDF'teki yazılar resimdir, seçilip kopyalanamaz. Ctrl+Z geri alır, Ctrl+Y yineler; Page Up ve Page Down sayfa değiştirir. Alttaki düğmelerle sayfa ekleyip silebilir, sayfalar arasında gidip gelebilirsiniz.

**Öğrencilere göster**e basınca tahta, bağlı bütün öğrencilerin ekranında ekran yayını gibi tam ekran açılır ve siz çizdikçe güncellenir. Öğrenciler tahtaya çizemez. Tahta paylaşılırken ekran yayını başlatılırsa tahta kapanır; tahta gösterilirse ekran yayını biter. **Sınıf** ile kartlara dönebilirsiniz, öğrenciler tahtayı görmeye devam eder; üstteki şeritte **Tahtaya dön** çıkar.

Kaydedilmeyen sayfalar program kapanınca silinir.

## Öğrencinin ekranını sınıfa gösterme

Ders sürerken bir öğrencinin kartına basıp ekranını büyütün ve **Sınıfa göster**e basın. O öğrencinin ekranının üstündeki uyarı "Ekranınız sınıfa gösteriliyor" olur; uyarı çıkmadan hiçbir görüntüsü başka bilgisayara gitmez. Sonra ekranı, öteki bütün öğrencilerde sizin ekran yayınınız gibi tam ekran açılır. Gösterilen öğrenci kendi bilgisayarını kullanmaya devam eder: ona yayın gelmez, kilit de onu tutmaz. Siz ızgaraya dönebilir, başka öğrencileri büyütebilirsiniz; gösterme sürer.

Öğrenci kendisi de isteyebilir: sağ alttaki Sınıf simgesinin menüsünde **Ekranımı sınıfa göstermek istiyorum**u işaretler. Kartında "Ekranını sınıfa göstermek istiyor" çıkar; **Göster** ekranı sınıfa açar, **Hayır** isteği kaldırır. İstek yalnızca bir sorudur, siz onaylamadan hiçbir şey gösterilmez.

**Göstermeyi bitir** (büyütülmüş ekranda ya da üstteki şeritte) gösterimi kaldırır. Dersi bitirmek, ekran yayını ya da tahta başlatmak, başka bir öğrenciyi göstermek veya öğrencinin bağlantısının kopması da kaldırır. Başlangıcı ve bitişi kayıt dosyasına yazılır; kayıt yazılamazsa gösterim başlamaz.

Görüntü, öğrencinin öğretmene gönderdiği büyütülmüş görüntüdür; öğrenciler birbirine bağlanmaz.

## Söz isteme ve sohbet

Öğretmen programında **Sohbet**e basınca sağda bir panel açılır. Üstteki üç kutu öğrencilerin ne yapabileceğini belirler: **söz isteyebilir**, **öğretmene yazabilir**, **sınıfa yazabilir**. Program her açıldığında üçü de kapalıdır. Kapalı olan şey öğrencinin menüsünde soluk görünür.

Öğrenci, sağ alttaki Sınıf simgesinin menüsünde **Söz istiyorum**u işaretler ya da sohbet penceresindeki **Söz iste**ye basar. Kartında "Söz istiyor" çıkar, panelde de söz isteyenler sırasıyla listelenir. **Söz ver** isteği kaldırır. Öğrenci isteğini geri alabilir; ders bitince, bağlantı kopunca ya da söz istemeyi kapattığınızda bütün istekler düşer.

Menüdeki **Sohbet** öğrencinin sohbet penceresini açar. İki sekmesi vardır: **Öğretmen** (yalnızca siz görürsünüz) ve **Sınıf** (bütün bağlı öğrenciler görür). Sınıf mesajları önce size gelir, siz herkese iletirsiniz; mesajın üstündeki ad, sizin karta verdiğiniz addır. Panelin **Sınıf** sekmesinde siz de sınıfa yazarsınız; bir mesajın üstüne gelince çıkan **Sil** onu herkesin penceresinden kaldırır. **Öğrenciler** sekmesinde bir öğrenciye tıklayınca onunla olan özel sohbet açılır; yeni mesajlar kartta ve sekmede sayı olarak görünür. Size özel yazdığınızda öğrencinin penceresi kendiliğinden açılır.

Bir mesaj en çok 500 karakterdir; bir öğrenci iki saniyede bir mesaj gönderebilir. Mesajlar diske yazılmaz, program kapanınca silinir. Sonradan bağlanan öğrenci sınıf sohbetinin son 40 mesajını görür; ders başlarken ve bitince bu geçmiş silinir, sonraki derste bağlananlara gitmez (o an açık pencerelerde kalır). Öğretmenin mesajları öğrenci penceresinde mavi bir "Öğretmen" rozetiyle çıkar; hiçbir öğrenci adı bu rozeti taşıyamaz. Adı "Öğretmen", "Hoca" ya da "Siz" gibi okunan öğrencinin adının sonuna ayrıca "(öğrenci)" eklenir. Özel mesajlar ise yalnızca o bağlantı sürerken öğrencinin penceresinde durur: yeniden bağlanınca gelmez, çünkü o bilgisayarda artık başka biri oturuyor olabilir. Siz özel konuşmanın tamamını görmeye devam edersiniz; bağlı olmayan öğrenciye özel mesaj yazılamaz.

## Sessiz kurulum

Yönetici yetkisiyle çalıştırın. Hiçbir pencere açılmaz.

| Komut | Sonuç |
|---|---|
| `Sinif-Kurulum-<sürüm>-windows-amd64.exe /S /ROLE=student` | Öğrenci bilgisayarı kurar |
| `Sinif-Kurulum-<sürüm>-windows-amd64.exe /S /ROLE=teacher` | Öğretmen bilgisayarı kurar |
| `Sinif-Kurulum-<sürüm>-windows-amd64.exe /S` | Kurulu programı günceller |
| `Sinif-Kurulum-<sürüm>-windows-amd64.exe /S /ROLE=student /IMAGE` | Disk imajı alınacak bilgisayarı kurar |
| `Sinif-Kurulum-<sürüm>-windows-amd64.exe /S /UNINSTALL` | Kaldırır, öğretmen verilerini saklar |
| `Sinif-Kurulum-<sürüm>-windows-amd64.exe /S /UNINSTALL /PURGE` | Kaldırır, öğretmen verilerini de siler |

Çıkış kodları: `0` başarılı, `1` hata, `2` yanlış seçenek, `3` bilgisayar diğer rolle kurulu. Komut satırında sonucu görmek için `start /wait Sinif-Kurulum-<sürüm>-windows-amd64.exe /S` yazın. Hatanın ayrıntısı `C:\Program Files\Sinif\kurulum.log` dosyasındadır.

Sessiz kurulumdan sonra öğrenci bilgisayarı öğretmenin listesinde görünür. Eşleştirme yine bilgisayarın başında yapılır.

## Güncelleme

Yeni `Sinif-Kurulum-<sürüm>-windows-amd64.exe` dosyasını çalıştırıp güncellemeyi seçin. Rol, kimlik, eşleşmeler ve cihaz listesi korunur. Açık program kapatılır, bu yüzden ders sırasında güncellemeyin.

0.9.4 ve önceki sürümler uzaktan güncellenemez: her bilgisayarı bir kez bu yolla 0.10'a geçirin. Sonraki güncellemeler uzaktan yapılabilir. 0.10 GitHub'a bakmaz: öğretmen bilgisayarını bir kez **Güncelleme dosyası seç…** ile 0.11'e geçirin.

## Uzaktan güncelleme

Güncelleme, programı geliştirenin imzaladığı tek bir `.sinifguncelleme` dosyasıdır. Program yalnızca kendi anahtarıyla imzalanmış ve kendisinden yeni bir sürümü kabul eder.

### GitHub'dan

Öğretmen programı açılışta ve açık kaldıkça 6 saatte bir GitHub'daki son sürüme bakar. Yeni sürüm varsa **Yeni sürüm var** penceresi çıkar ve sürüm notlarını gösterir:

- **Güncelle** dosyayı indirir, imzasını denetler ve kurar. Yönetici izni sorulmaz. Program kapanır ve kurulum bitince yeni sürümle kendiliğinden açılır.
- **Sonra** pencereyi kapatır; aynı sürüm için yeniden çıkmaz. Yeni sürüm **Bilgi**'de kalır, oradan da kurulabilir.

**Bilgi**'deki **Otomatik güncelleme** açıksa pencere çıkmaz: yeni sürüm açılışta sormadan indirilip kurulur. Program açıkken bulunan sürüm ders bölünmesin diye kendiliğinden kurulmaz, yalnızca haber verilir; program bir sonraki açılışında kurar. Bu ayar bilgisayardaki bütün Windows hesapları için geçerlidir, başlangıçta kapalıdır. Ders, yayın, kilit veya dosya gönderimi sürerken kurulum başlamaz.

Öğrenciler internete çıkmaz. Öğretmen bilgisayarı yeni sürümle açıldığında öğrenciler güncellemeyi ondan, yerel ağdan alır.

Programın internete çıktığı tek yer budur. GitHub'a yalnızca programın sürümü gider; öğrenci, cihaz veya kullanıcı bilgisi gitmez. GitHub okulun IP adresini görür. Okulun güvenlik duvarı `api.github.com`, `github.com` ve `objects.githubusercontent.com` adreslerine HTTPS ile izin vermelidir. Program Windows'un vekil sunucu (proxy) ayarını okumaz; okul internete vekil sunucuyla çıkıyorsa `HTTPS_PROXY` ortam değişkeni gerekir, yoksa güncelleme elle yapılır. İnternet yoksa pencere çıkmaz; **Bilgi**'de son kontrolün yanında "GitHub'a ulaşılamadı" yazar.

**Bilgi**'nin "Bu bilgisayar" bölümü programın son güncellendiği zamanı, GitHub'a son ve sonraki bakış zamanını ve sürüm notlarını (yeni sürüm varsa onun, yoksa kurulu sürümün) gösterir.

### Dosyayla

Öğretmen bilgisayarında:

1. Üstteki araç çubuğunda **Bilgi**'ye basın.
2. **Güncelleme dosyası seç…** ile dosyayı seçin.
3. Dosya bu bilgisayardan yeniyse **Bu bilgisayarı güncelle**'ye basın. Program kapanır ve yeni sürümle kendiliğinden açılır. 0.10'dan geçerken Windows yönetici izni sorar ve programı yeniden elle açmanız gerekir.
4. Program yeni sürümle açıldığında seçtiğiniz dosya hazırdır. Eski sürümdeki öğrenciler bağlandıklarında güncellemeyi kendiliğinden alır; o sırada bağlı olanlar için **Öğrencileri güncelle**'ye basın.

Ders, yayın, kilit veya dosya gönderimi sürerken öğrenciler güncellenmez. Öğrenci kartında güncellemenin yüzdesi, sonra "Güncelleme kuruluyor" görünür; öğrenci programı birkaç saniye kapanıp yeni sürümle açılır. Başarısız olursa kartta nedeni yazar ve program kendiliğinden yeniden denemez: **Öğrencileri güncelle** yeniden dener.

Bir öğrenci öğretmenden yeni sürümdeyse öğretmen ekranında uyarı çıkar; öğretmen bilgisayarını güncelleyin.

Öğrenci, simgenin sağ tık menüsündeki **Bilgi** ile sürümünü ve son güncellemenin sonucunu görür, gerekirse **Öğretmenden güncelleme iste**'ye basar. Güncellemeyi öğrenci programı değil, kurulumun eklediği `SinifGuncelle` zamanlanmış görevi kurar.

## Disk imajıyla kopyalanan bilgisayarlar

Her bilgisayarın kendine ait bir kimliği vardır ve öğretmen bilgisayarı onu bu kimlikle tanır. Kimliği olan bir bilgisayarın imajı alınırsa bütün kopyalar aynı kimliği taşır. Bunlar öğretmen ekranında tek bilgisayar gibi görünür ve sırayla birbirinin bağlantısını keser.

Doğru yol:

1. İmajı alınacak bilgisayarı `/IMAGE` seçeneğiyle kurun. Program kurulur ama kimlik oluşturulmaz.
2. O bilgisayarda **Kimliği oluştur**a basmayın ve eşleştirme yapmayın. İmajı alın.
3. İmajı dağıtın.
4. Her kopyada Başlat menüsünden **Öğretmenle eşleştir**i açın, **Kimliği oluştur**a basın ve eşleştirin.

İmajı `/IMAGE` kullanmadan aldıysanız her kopyada programı kaldırıp yeniden kurun, sonra eşleştirin. Güncelleme yapmak kimliği değiştirmez.

Öğretmen bilgisayarının imajını başka bilgisayarlara dağıtmayın. Taşımak için yedeği kullanın.

## Deep Freeze ve benzeri programlar

Bu programlar yeniden başlatınca diski eski haline döndürür. Dondurma açıkken yapılan kurulum, eşleştirme ve güncelleme ilk yeniden başlatmada kaybolur.

**Öğrenci bilgisayarı:**

1. Dondurmayı kapatıp bilgisayarı yeniden başlatın.
2. Programı kurun ve eşleştirin. Öğretmen ekranında bağlı göründüğünü denetleyin.
3. Dondurmayı açın.

Güncellerken, yeniden eşleştirirken ve kaldırırken de önce dondurmayı kapatın.

**Öğretmen bilgisayarı:** Dondurmamanız önerilir. Yeni eklenen cihazlar, adlar, sıralama ve izleme kayıtları her yeniden başlatmada silinir. Dondurmak zorundaysanız `C:\ProgramData\Sinif` klasörünü dondurmanın dışında bırakın.

## Yedek alma ve geri yükleme

Öğretmen programında **Yedek al**a basın. Yedek, cihaz listesini ve öğretmen kimliğini ayrı bir parolayla şifreli tek dosyada saklar. Dosyayı bu bilgisayarın dışında tutun. Yeni cihaz ekledikçe yeniden yedek alın.

Geri yüklemek için önce **Oturumu kapat**a basın, sonra parola ekranında **Yedekten geri yükle** seçeneğini kullanın. Öğretmen parolası unutulduğunda da aynı yol geçerlidir. Öğrenci bilgisayarlarını yeniden eşleştirmeniz gerekmez. Yalnızca yedekten sonra eklenenleri yeniden eşleştirin.

Yeni bilgisayara taşıdıktan sonra eskisinde programı kaldırın. Aynı kimlik iki bilgisayarda birden çalışırsa öğrenciler hangisine bağlanacağını bilemez.

Yedek parolası unutulursa dosya açılamaz.

## Taşınabilir sürümden geçiş

0.12'den önce kurulmadan çalışan `Sinif-Ogretmen-…` ve `Sinif-Ogrenci-…` dosyaları da vardı. Bunlar artık yapılmıyor ve kendilerini güncellemiyor. Bu dosyaları kullanan bilgisayarlara kurulum dosyasını kurun:

1. **Öğretmen bilgisayarı:** Taşınabilir öğretmen programında **Yedek al**a basın. Programı kapatın. Kurulum dosyasıyla **Öğretmen bilgisayarı**nı kurun. Program açılınca parola ekranında **Yedeğim var, geri yükle**ye basın. Öğretmen kimliği ve cihaz listesi geri gelir; öğrenciler yeniden eşleştirilmez.
2. **Öğrenci bilgisayarları:** Taşınabilir öğrenci programını kapatın, kurulum dosyasıyla **Öğrenci bilgisayarı**nı kurun ve bilgisayarı yeniden eşleştirin. Kurulan program yeni bir kimlik oluşturur; öğretmen ekranındaki eski kaydı silin.
3. Taşınabilir dosyaları silin. Kurulu program bulunan bilgisayarda bu dosyalar zaten açılmaz. Taşınabilir sürümün verileri her Windows hesabının `%LOCALAPPDATA%\Sinif` klasöründe kalır; isterseniz `hatirlanan` dışındaki her şeyi silin. `hatirlanan`, kurulu öğretmen programının parolayı hatırladığı yerdir.

## Kaldırma ve rol değiştirme

Windows'un **Yüklü uygulamalar** listesinden **Sınıf Yönetimi**ni kaldırın. Yönetici izni gerekir. Rolü değiştirmek için programı kaldırıp diğer rolle yeniden kurun.

- Öğrenci bilgisayarında kimlik ve eşleşme de silinir. Öğretmen ekranında kalan eski kaydı elle silin.
- Öğretmen bilgisayarında verilerin saklanıp saklanmayacağı sorulur. Silmeden önce yedek alın.

## Windows Defender programı silerse

Windows Defender kurulumdan sonra `C:\Program Files\Sinif\sinif.exe` dosyasını `Trojan:Win32/Wacatac.B!ml` diyerek karantinaya alabilir. Bu durumda program açılmaz. Adın sonundaki `!ml`, uyarının bilinen bir virüse değil Defender'ın tahminine dayandığını gösterir. Program imzalı değildir ve ekranı izleyip uzaktan kontrol ettiği için uzaktan erişim programlarına benzer; Defender bu yüzden yanılabilir. Program kendini Defender'dan gizlemez ve dışlama eklemez; izin verme kararı bilgisayarın yöneticisinindir.

1. Önce dosyanın gerçekten bu programın dosyası olduğundan emin olun. Kurulum dosyasını yalnızca [GitHub'daki sürüm sayfasından](https://github.com/Eren-Seyfi/derslik/releases/latest) indirin. `certutil -hashfile <dosya> SHA256` ile bulduğunuz değeri sürümdeki `SHA256SUMS` dosyasıyla karşılaştırın. Değerler farklıysa dosyaya izin vermeyin.
2. Dosyayı geri almak için yönetici hesabıyla **Windows Güvenliği** > **Virüs ve tehdit koruması** > **Koruma geçmişi**'ni açın. Karantinadaki `sinif.exe` kaydında **Eylemler** > **Geri yükle**'ye basın. Program en geç bir dakika içinde yeniden açılır.
3. Dosya geri gelmiyorsa ya da kayıt silinmişse aynı kurulum dosyasını yeniden çalıştırıp güncellemeyi seçin. Kurulumdaki her adım yinelenebilir; rol, kimlik ve eşleşmeler korunur.
4. Hatalı tespiti Microsoft'a bildirin: [microsoft.com/wdsi/filesubmission](https://www.microsoft.com/wdsi/filesubmission). Dosya olarak kurulum dosyasını gönderin, tespit adını yazın. Microsoft dosyayı temiz bulursa Defender'ın tanımları güncellenir ve dosya başka bilgisayarlarda da silinmez.

Bütün laboratuvarda aynı sorun çıkıyorsa okulun BT yöneticisi kendi kararıyla Defender'a dışlama ekleyebilir. Bu, Grup İlkesi'nde (**Bilgisayar Yapılandırması** > **Yönetim Şablonları** > **Windows Bileşenleri** > **Microsoft Defender Virüsten Koruma** > **Dışlamalar** > **Yol Dışlamaları**) ya da Intune'da yapılır. Dışlamayı dar tutun: yalnızca `C:\Program Files\Sinif\sinif.exe` dosyasını ekleyin, klasörün tamamını eklemeyin. Yol dışlaması güncellemeden sonra da geçerli kalır. Dışlanan dosya taranmaz. Uzaktan güncellemeler yine de yayın anahtarıyla doğrulanır; bu denetim Defender'a bağlı değildir.

## Bilmeniz gerekenler

- Bu sürümün öğretmen ve öğrenci programları birbirinin eski sürümüyle ders yapamaz (protokol 9): öğretmen yeni sürüme geçince eski öğrenciler yalnızca güncellenebilir.
- Öğretmen bilgisayarında üç bağlantı noktası, yalnızca aynı alt ağdan gelen bağlantılara açılır: UDP 47600, TCP 47601 ve TCP 47602. Öğrenci bilgisayarında hiçbir bağlantı noktası açılmaz.
- Laboratuvarda Windows'un **Kullanıcı değiştir** özelliğini kullanmayın, oturumu kapatın. Açık bırakılan ilk oturum, ikinci kullanıcının ekranının izlenmesini engelleyebilir.
- İzleme veya kontrol sırasında öğrencinin ekranında kapatılamayan bir uyarı görünür. Kontrol sırasında öğrencinin fare imleci kırmızı olur; kontrol bitince eski haline döner.
- Öğretmen ekranını yayınlarken öğretmenin fare imleci öğrencilerde kırmızı görünür. Görüntü kalitesi ağın hızına göre kendiliğinden ayarlanır: ağ yetiştiğinde kayıpsızdır.
