# Aşama 5 notları: kurulum, görev, güncelleme, yedek

## Kurulum programı

- NSIS yerine aynı modülden derlenen Go programı (`cmd/setup`, `internal/setup`). `makensis` geliştirme makinesinde ve depolarında yok. Yeni bağımlılık gerekmedi, kararlar Linux'ta, akış Wine'da denenebiliyor.
- Aynı komut iki kez derlenir. `payload` boşsa `kaldir.exe`, doluysa `SinifKurulum.exe` olur. Böylece WebView2 kaldırma programına girmez.
- WebView2: Microsoft'un "Evergreen Standalone Installer x64" dosyası `build/webview2/MicrosoftEdgeWebView2RuntimeInstallerX64.exe` adıyla konur, repoya girmez. Yoksa `make windows` uyarır; oluşan dosya WebView2'si olmayan bilgisayarda hiçbir şeyi değiştirmeden durur.
- "Kurulu" sayılmak için hem Program Files'taki exe hem geçerli `role.json` gerekir. Tek başına `role.json` sayılmaz, çünkü ProgramData'da standart kullanıcı da klasör açabilir.
- Sıra: görevi kapat, pencerelere kapanma isteği gönder, 4 saniye sonra süreci bitir, WebView2, dosyayı yanına yazıp yer değiştir, izinler, rol, role özel adımlar, "Yüklü uygulamalar" kaydı. Hata olursa eski görev yeniden açılır. Her adım yinelenebilir.
- Güncelleme kimlik ve eşleşme dosyalarına dokunmaz. İlk kurulumda yöneticiye ait olmayan hazır dosyalar silinir.
- Güvenlik duvarında önce programın bütün kuralları silinir. Windows'un kendi sorusuna "İptal" denince eklenen engelleme kuralı bizimkini geçersiz kılardı.
- Yöneticiye ait olmayan hazır klasör devralınmaz: onu açan kişi tanıtıcısını açık tutup izin değişikliğinden sonra da kullanabilirdi. Klasör `.yabanci-<sayı>` adıyla kenara alınır, yenisi doğru izinlerle oluşturulur. Denetim ve değişiklik aynı tanıtıcı üzerinden yapılır, içeriğe yayılmaz.
- Wine dosya sahibini saklamaz. Güncelleme döngüsü orada yalnızca sahiplik denetimi geçici olarak kapatılmış bir kopyayla denendi; `internal/acl` testi de Wine'da atlanır, yönetici yetkisiyle gerçek Windows'ta çalışır.
- Öğretmen klasöründe kullanıcılar dosyaları değiştirebilir ama klasörün kendisini silemez; yerine bağlantı konamaz.
- Çalışan `kaldir.exe` Windows'un Temp klasörüne eşsiz adla taşınır ve açılışta silinir. Aynı adla bırakılsaydı araya giren yeni kurulumun dosyası silinirdi.

## Zamanlanmış görev

- `S-1-5-32-545` (Kullanıcılar) grubu, en düşük yetki, `IgnoreNew`, süre sınırı yok, pilde çalışır, öncelik 5 (varsayılan 7 süreci yavaşlatır).
- Oturum açma tetikleyicisi dakikada bir yinelenir. Kayıt tetikleyicisi, kurulum anında açık oturum için.
- Görev programı `--background` ile açar: pencere açılmaz, çalışan kopya varsa ona dokunulmaz. Elle açılan ikinci kopya eşleştirme penceresini getirir.
- `IgnoreNew`'un ikinci bir Windows oturumunda ne yaptığı belgelerde bulunamadı. `Parallel` seçilmedi: iki oturum aynı kimlikle bağlanıp birbirini atardı.

## Kimlik ve disk imajı

- Kimlik normal kurulumda oluşur, çünkü öğrenci eşleşmeden önce ağda görünmeli. `/IMAGE` ile oluşmaz; eşleştirme penceresi "Kimliği oluştur" düğmesini gösterir ve `--prepare` UAC ile çalışır.

## Yedek

- `identity.SealBackup`: Argon2id + XChaCha20-Poly1305, kimlik ve cihaz listesi birlikte şifreli. Dosyada yalnızca biçim adı, KDF ayarları ve nonce açıktır.
- Yedek alırken öğretmen parolası yeniden sorulur: açık bırakılmış programdan kimlik çalınamasın.
- Geri yükleme kilitliyken de çalışır (parola unutulduysa). Eski dosyalar `.old` adıyla kalır.
- Dosya yolunu Go seçtirir, arayüz yol veremez.

## Aşama 4 sonrası güvenlik düzeltmeleri

- `--save-pairing` verisi yetkisiz programdan gelir. Artık yetkili süreç öğretmenin adını ve parmak izini kendi penceresinde sorar. Varsayılan yanıt "Hayır"dır.
- Eşleştirme penceresi kapanınca onay geri alınır: süren denemeler kesilir, kod yenilenir. Yalnızca yönetici izni bekleyen kayıt sürer.
- Ağdan gelen istekler pencereyi 30 saniyede en çok bir kez öne getirir. Yanıtlanmadan kapatılan soru da ret gibi 30 saniye sessizlik başlatır. Süren bir isteğin yerini yenisi alamaz.

## Denenenler

Linux: bütün testler. Wine: sessiz kurulum, güncelleme, çalışan programın değiştirilmesi, rol çakışması, kaldırma, `/IMAGE`, `/PURGE`, pencereler, kısayollar, görev tanımının kabulü.

Yalnızca gerçek Windows'ta denenebilir: görevin çalışması ve izinleri, klasör izinleri, güvenlik duvarı kuralları, WebView2 kurulumu, UAC adımları, yetkili onay penceresi, dosya seçme pencereleri, kaldırma programının açılışta silinmesi.
