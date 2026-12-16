# Sınıf: kurulum belgesi

Bu belge, programı okul bilgisayarlarına kuran kişi içindir. Windows 10 veya 11 (64 bit) ve yönetici hesabı gerekir. İnternet gerekmez.

## İlk kurulum

Önce öğretmen bilgisayarını, sonra öğrenci bilgisayarlarını kurun. Hepsinde aynı dosya kullanılır: `SinifKurulum.exe`.

1. Dosyaya çift tıklayın ve Windows izin isteyince **Evet** deyin. Windows "kişisel bilgisayarınızı korudu" derse **Ek bilgi**, sonra **Yine de çalıştır**a basın. Program imzalı olmadığı için bu uyarı çıkar.
2. **Öğretmen bilgisayarı** veya **Öğrenci bilgisayarı**nı seçin.
3. Öğretmen bilgisayarında program açılınca bir parola belirleyin. Bu parola unutulursa ve yedek yoksa bütün öğrenci bilgisayarlarının yeniden eşleştirilmesi gerekir.

Öğrenci programı bundan sonra her oturum açıldığında kendiliğinden başlar. Kapatılırsa en geç bir dakika içinde yeniden açılır.

## Eşleştirme

Her öğrenci bilgisayarı bir kez eşleştirilir. İki bilgisayar aynı ağda olmalıdır.

1. Öğretmen bilgisayarında **Ağdaki cihazları tara**ya basın.
2. Öğrenci bilgisayarının yanındaki **Bağlantı kur**a basın.
3. Öğrenci bilgisayarında **Onayla**ya basın. Ekranda 6 karakterlik bir kod çıkar.
4. Kodu öğretmen bilgisayarına yazın.
5. Öğrenci bilgisayarında Windows yönetici izni ister. **Evet** deyin.
6. Açılan soruda öğretmenin adını ve parmak izini, öğretmen bilgisayarındaki **Ağdaki cihazlar** penceresinde yazanla karşılaştırın. Aynıysa onaylayın.

Öğrenci bilgisayarındaki pencere kapandıysa Başlat menüsünden **Öğretmenle eşleştir**i açın. Bilgisayar listede çıkmıyorsa aynı pencerede **Öğretmen bulunamıyorsa**ya basıp öğretmen bilgisayarının IP adresini yazın.

## Sessiz kurulum

Yönetici yetkisiyle çalıştırın. Hiçbir pencere açılmaz.

| Komut | Sonuç |
|---|---|
| `SinifKurulum.exe /S /ROLE=student` | Öğrenci bilgisayarı kurar |
| `SinifKurulum.exe /S /ROLE=teacher` | Öğretmen bilgisayarı kurar |
| `SinifKurulum.exe /S` | Kurulu programı günceller |
| `SinifKurulum.exe /S /ROLE=student /IMAGE` | Disk imajı alınacak bilgisayarı kurar |
| `SinifKurulum.exe /S /UNINSTALL` | Kaldırır, öğretmen verilerini saklar |
| `SinifKurulum.exe /S /UNINSTALL /PURGE` | Kaldırır, öğretmen verilerini de siler |

Çıkış kodları: `0` başarılı, `1` hata, `2` yanlış seçenek, `3` bilgisayar diğer rolle kurulu. Komut satırında sonucu görmek için `start /wait SinifKurulum.exe /S` yazın. Hatanın ayrıntısı `C:\Program Files\Sinif\kurulum.log` dosyasındadır.

Sessiz kurulumdan sonra öğrenci bilgisayarı öğretmenin listesinde görünür. Eşleştirme yine bilgisayarın başında yapılır.

## Güncelleme

Yeni `SinifKurulum.exe` dosyasını çalıştırıp güncellemeyi seçin. Rol, kimlik, eşleşmeler ve cihaz listesi korunur. Açık program kapatılır, bu yüzden ders sırasında güncellemeyin.

Öğretmen ve öğrenci bilgisayarlarını birlikte güncelleyin. Sürümler uyuşmazsa öğretmen ekranında "güncelleme gerekli" yazar.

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

Geri yüklemek için parola ekranında **Yedekten geri yükle** seçeneğini kullanın. Öğretmen parolası unutulduğunda da aynı yol geçerlidir. Öğrenci bilgisayarlarını yeniden eşleştirmeniz gerekmez. Yalnızca yedekten sonra eklenenleri yeniden eşleştirin.

Yeni bilgisayara taşıdıktan sonra eskisinde programı kaldırın. Aynı kimlik iki bilgisayarda birden çalışırsa öğrenciler hangisine bağlanacağını bilemez.

Yedek parolası unutulursa dosya açılamaz.

## Kaldırma ve rol değiştirme

Windows'un **Yüklü uygulamalar** listesinden **Sınıf Yönetimi**ni kaldırın. Yönetici izni gerekir. Rolü değiştirmek için programı kaldırıp diğer rolle yeniden kurun.

- Öğrenci bilgisayarında kimlik ve eşleşme de silinir. Öğretmen ekranında kalan eski kaydı elle silin.
- Öğretmen bilgisayarında verilerin saklanıp saklanmayacağı sorulur. Silmeden önce yedek alın.

## Bilmeniz gerekenler

- Öğretmen bilgisayarında üç bağlantı noktası, yalnızca aynı alt ağdan gelen bağlantılara açılır: UDP 47600, TCP 47601 ve TCP 47602. Öğrenci bilgisayarında hiçbir bağlantı noktası açılmaz.
- Laboratuvarda Windows'un **Kullanıcı değiştir** özelliğini kullanmayın, oturumu kapatın. Açık bırakılan ilk oturum, ikinci kullanıcının ekranının izlenmesini engelleyebilir.
- İzleme veya kontrol sırasında öğrencinin ekranında kapatılamayan bir uyarı görünür.
