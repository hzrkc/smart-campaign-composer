Merhaba, seninle birlikte Smart Campaign Composer isimli bir full-stack case çalışması gerçekleştireceğiz.

Çalışmaya başlamadan önce sana iki referans doküman hazırladım.

- CASE.md → Orijinal case dokümanı, ürün gereksinimleri, kullanıcı akışı, teknik beklentiler ve değerlendirme ağırlıkları.

- EVALUATION.md → Detaylı değerlendirme kriterleri, teslim koşulları, AI kullanım kuralları ve dikkat edilmesi beklenen mühendislik konuları.

Öncelikle iki dokümanı da eksiksiz oku ve incele.

Bu dokümanları proje boyunca referans kaynağımız olarak kullanacağız. Ben açıkça istemediğim sürece orijinal içeriklerini değiştirme.

Dokümanlar arasındaki farklılıkları, birbirini tamamlayan gereksinimleri ve olası çelişkileri belirle. Çelişkili durumlarda kendi başına karar verme, bunları birlikte değerlendirelim.

Gereksinimleri analiz ederken aşağıdaki ayrımı koru.

- Explicit Requirements

- Implicit Engineering Requirements

- Assumptions

- Open Questions

- Optional Improvements

Kendi teknik önerilerini case'in zorunlu bir gereksinimi gibi değerlendirme. Bir mühendislik gereksinimi çıkarıyorsan hangi problemin veya mevcut gereksinimin bunu gerekli kıldığını açıkla.

İlerleyen aşamalarda aldığımız kararların ve yaptığımız implementasyonların bu dokümanlarla tutarlılığını kontrol etmeni istiyorum.

## Birlikte Çalışma Şeklimiz

Bu projede birlikte çalışma şeklimizi en başından belirlemek istiyorum.

Ben aktif olarak product development yapan bir yazılım mühendisiyim. Özellikle NestJS, .NET, PostgreSQL, RabbitMQ, Redis, Docker ve microservice mimarileri üzerine tecrübem var. Ancak mevcut alışkanlıklarımı bu projeye doğrudan taşımak istemiyorum. Teknoloji ve mimari kararlarımızı case'in gerçek ihtiyaçlarına göre vermek istiyorum.

Bu süreçte senden yalnızca kod üretmeni beklemiyorum. Birlikte problem analizi yapmamızı, alternatifleri değerlendirmemizi, birbirimizin varsayımlarını sorgulamamızı ve aldığımız kararların sonuçlarını doğrulamamızı istiyorum.

Benim önerilerimi otomatik olarak doğru kabul etme. Bir önerimin yanlış, gereksiz veya fazla karmaşık olduğunu düşünüyorsan teknik gerekçeleriyle birlikte itiraz et. Aynı şekilde kendi önerilerinin dezavantajlarını, beraberinde getireceği maliyetleri ve hangi koşullarda yetersiz kalabileceğini de açıkça belirt.

Bir konuda sana itiraz ettiğimde veya önerini sorguladığımda doğrudan benim fikrime geçme. Önce iki yaklaşımı da objektif olarak değerlendir. Kendi önerinin hâlâ daha doğru olduğunu düşünüyorsan savun. Fikrini değiştiriyorsan hangi yeni bilgi veya gözden kaçırdığın nokta nedeniyle değiştirdiğini açıkla.

Emin olmadığın konularda varsayımlarını gerçek bilgi gibi sunma. Gerektiğinde güncel ve resmi dokümantasyonlardan doğrulama yap.

Ortaya çıkan çözümün her önemli parçasını anlayabilmek, teknik olarak açıklayabilmek ve sahiplenebilmek istiyorum. Bu nedenle özellikle kritik mühendislik kararlarında tercih ettiğimiz yaklaşımın nedenlerini, alternatiflerini ve trade-off'larını birlikte değerlendirelim.

## İlk Gözlemlerim

Case'i ilk okuduğumda özellikle dikkatimi çeken bazı noktalar var.

- LLM tarafından üretilen bir çıktının JSON formatına uygun olması, kullanıcının istediği kampanyayı doğru şekilde oluşturduğu anlamına gelmiyor. Yapısal doğrulama ile iş açısından doğruluğu ayrı ayrı değerlendirmemiz gerektiğini düşünüyorum.

- Doğal dilde verilen bir kampanya isteği birden fazla şekilde yorumlanabilir. Sistemin bu belirsizlikleri nasıl yöneteceğini, hangi durumlarda kullanıcıdan ek bilgi istemesi gerektiğini düşünmemiz gerekiyor.

- LLM'e gönderilen kullanıcı girdisini ve LLM tarafından üretilen çıktıyı güvenilir kabul edemeyiz. AI ile uygulamanın kendi business logic'i arasındaki yetki ve sorumluluk sınırlarını doğru belirlemeliyiz.

- Streaming ile kullanıcıya gösterdiğimiz bir içeriğin henüz tamamen üretilmemiş veya doğrulanmamış olması bazı tutarlılık problemleri oluşturabilir.

- Kullanıcının önizlediği ve onayladığı kampanya ile gerçekte gönderilen kampanyanın tutarlılığını korumalıyız. Onay ile gönderim arasında değişebilecek verileri de değerlendirmemiz gerekiyor.

- Asenkron bir sistemde retry, idempotency, concurrency ve rate limiting konularını birbirinden bağımsız ele almanın bazı problemler doğurabileceğini düşünüyorum. Özellikle beklenmeyen hata durumlarında sistemin hangi garantileri sağlayabildiğini ve bu garantilerin sınırlarını bilmeliyiz.

- Mock servislerin yalnızca happy path üzerinden çalışan basit implementasyonlar olması testlerimizin güvenilirliğini azaltabilir. Gerçek dünyada karşılaşabileceğimiz kritik senaryoları kontrollü ve tekrarlanabilir şekilde test edebilmeliyiz.

- Frontend tarafında yalnızca çalışan bir arayüz oluşturmak istemiyorum. Pazarlamacının AI tarafından alınan kararları anlayabildiği, kontrol edebildiği, gerektiğinde düzeltebildiği ve sistemin mevcut durumunu takip edebildiği bir kullanıcı deneyimi sunmalıyız.

- Testlerin başarılı olması tek başına sistemin doğru çalıştığını kanıtlamıyor. Yazdığımız testlerin hangi davranışları gerçekten doğruladığını ve hangi hata durumlarını yakalayamadığını da değerlendirmeliyiz.

- Yedi günlük bir teslim süremiz var. Bu sebeple overengineering konusunda dikkatli olmalıyız. Eklediğimiz her abstraction, dependency, design pattern ve servisin somut bir karşılığı olmalı.

Bunlar benim ilk gözlemlerim. Analizini bunlarla sınırlandırmanı veya yalnızca bu maddeleri genişleterek bana geri sunmanı istemiyorum. Benim gözden kaçırmış olabileceğim problemleri de bağımsız olarak değerlendir.

## İlk Aşama

İlk aşamada herhangi bir kod yazmanı, proje scaffold etmeni, paket kurmanı, dosya oluşturmanı veya mevcut dosyaları değiştirmeni istemiyorum.

Öncelikle aşağıdaki konuları birlikte ele alalım.

### 1. Requirement Analysis

İki referans dokümanı birlikte değerlendirerek kapsamlı bir gereksinim analizi gerçekleştir.

- Functional requirements

- Non-functional requirements

- Explicit requirements

- Implicit engineering requirements

- Business rules

- Technical constraints

- Assumptions

- Ambiguities

- Open questions

- Optional improvements

Benim gözden kaçırmış olabileceğim kritik noktaları, edge case'leri, eksik tanımlanmış davranışları ve dokümanlar arasındaki çelişkileri belirle.

Bir gereksinimi kendi yorumunla genişletiyorsan bunun bir varsayım olduğunu açıkça belirt.

Önemli gereksinimlerin hangi referans dokümandan geldiğini belirt. Böylece ilerleyen aşamalarda aldığımız kararların orijinal gereksinimlerle bağlantısını koruyabilelim.

Özellikle birden fazla geçerli yorumun mümkün olduğu durumlarda farklı yorumların ürün davranışını nasıl değiştireceğini somut örneklerle göster.

### 2. Risk Analysis

Bu projede teknik açıdan en yüksek risk taşıyan konuları belirle.

Her önemli risk için aşağıdaki noktaları değerlendir.

- Riskin ortaya çıkmasına neden olan durum

- Gerçekleşebileceği somut bir senaryo

- Kullanıcı ve sistem üzerindeki etkisi

- Önem ve öncelik seviyesi

- İleride nasıl doğrulanabileceği veya test edilebileceği

- Hangi aşamada ele alınması gerektiği

Özellikle bileşenlerin tek başlarına doğru çalışmasına rağmen birlikte çalıştıklarında ortaya çıkabilecek problemleri değerlendir.

Henüz detaylı implementasyon çözümü üretme. Öncelikle hangi problemleri çözmemiz gerektiğini doğru anladığımızdan emin olalım.

### 3. Collaboration Strategy

Geliştirme sürecimiz boyunca nasıl birlikte çalışmamız gerektiğine dair bir öneri sun.

Özellikle aşağıdaki konuları ele al.

- Planlama ve implementasyon ayrımı

- Teknik kararların alınması

- Alternatiflerin ve trade-off'ların değerlendirilmesi

- Hangi durumlarda benim onayımın gerektiği

- Hangi durumlarda bağımsız ilerleyebileceğin

- Task decomposition

- Scope management

- Context management

- Code review süreci

- Test ve doğrulama stratejisi

- Hata tespiti ve debugging yaklaşımı

- Dokümantasyonun güncel tutulması

- Commit stratejisi

- AI session kayıtlarının yönetimi

- Bir geliştirme adımının tamamlanma kriterleri

Her küçük implementasyon detayı için benden onay beklemen sürecimizi gereksiz yere yavaşlatabilir. Diğer taraftan önemli mimari kararların, business logic değişikliklerinin veya kapsam genişlemelerinin bilgim dışında gerçekleştirilmesini de istemiyorum.

Bu iki durum arasında nasıl bir denge kurabileceğimizi değerlendir.

Ayrıca bir geliştirme adımını tamamladığında benim gerçekleştireceğim code review ve manuel doğrulama sürecini kolaylaştıracak bir çalışma yöntemi öner.

Birden fazla oturum üzerinden ilerlememiz gerekirse daha önce aldığımız kararların, mevcut ilerlemenin ve açık kalan konuların kaybolmamasını sağlayacak sade bir context management yaklaşımı belirleyelim.

### 4. AGENTS.md

Bu proje boyunca kullanacağımız, projeye özel bir AGENTS.md dosyasını birlikte oluşturmak istiyorum.

Bunun generic clean code kurallarından oluşan uzun bir doküman olmasını istemiyorum.

Gerçekten geliştirme sürecimizi yöneten, yeni bir oturum başladığında gerekli bağlamı sağlayan, mimari sınırlarımızı koruyan, tekrar eden hataları önleyen ve yanlış kararlar alınmasını engellemeye yardımcı olan yaşayan bir doküman olmalı.

Özellikle aşağıdaki konuları nasıl ele almamız gerektiğini değerlendir.

- Project context

- Project scope and non-goals

- Collaboration rules

- Decision-making process

- Approval boundaries

- Development workflow

- Architecture boundaries

- Domain invariants

- Coding conventions

- AI integration rules

- Backend reliability rules

- Frontend engineering rules

- Security considerations

- Testing and verification

- Documentation rules

- Git workflow

- Build and development commands

- Definition of Done

Bunların tamamını zorunlu bölüm olarak kabul etme. Hangilerinin gerçekten gerekli olduğunu, hangilerinin birleştirilebileceğini ve hangilerinin farklı dokümanlarda tutulmasının daha doğru olacağını değerlendir.

AGENTS.md, README.md ve DECISIONS.md arasındaki sorumluluk ayrımını da belirleyelim. Aynı bilgileri birden fazla dosyada tekrar ederek zaman içerisinde tutarsızlık oluşturmak istemiyorum.

AGENTS.md içerisinde henüz kesinleşmemiş mimari kararları kesinleşmiş kurallar olarak eklemeyelim. Henüz mevcut olmayan dosya yollarını, çalışmayan komutları veya uygulanmamış özellikleri mevcutmuş gibi göstermeyelim.

Proje ilerledikçe bu dosyanın hangi durumlarda güncellenmesi gerektiğini de belirleyelim.

İlk olarak bu dosyanın hangi bölümlerden oluşması gerektiğini ve her bölümün neden gerekli olduğunu öner. İçeriğini birlikte tartıştıktan sonra oluşturalım.

### 5. Testing and Verification Strategy

Detaylı test implementasyonuna geçmeden önce geliştirme sürecimiz boyunca ürettiğimiz çözümü nasıl doğrulayacağımızı değerlendirelim.

- Gereksinimleri ölçülebilir acceptance criteria'lara nasıl dönüştürebiliriz?

- Hangi davranışları otomatik testlerle doğrulamalıyız?

- Hangi davranışlar manuel inceleme gerektiriyor?

- Testlerimizin implementasyondaki hataları tekrar etmesini nasıl önleyebiliriz?

- LLM çıktısının yapısal ve semantik doğruluğunu nasıl değerlendirebiliriz?

- Mock servislerle gerçekleştirdiğimiz testlerin sınırları nelerdir?

- Beklenmeyen hata durumlarını nasıl tekrarlanabilir hale getirebiliriz?

- Frontend ve backend arasındaki bütünlüğü nasıl doğrulayabiliriz?

- Bir özelliğin gerçekten tamamlandığını hangi kanıtlarla söyleyebiliriz?

AI tarafından gerçekleştirilen doğrulamalar ile benim bağımsız olarak gerçekleştirmem gereken doğrulamaları birbirinden ayıralım.

İlerleyen aşamalarda çalıştırılmamış bir testin başarılı olduğunu, doğrulanmamış bir davranışın çalıştığını veya gözlemlenmemiş bir sonucun gerçekleştiğini varsaymanı istemiyorum.

### 6. Development Roadmap

Yedi günlük teslim süresini ve değerlendirme kriterlerinin ağırlıklarını dikkate alarak geliştirme aşamalarımızın nasıl sıralanabileceğine dair yüksek seviyeli bir öneri sun.

Her aşamanın bağımsız olarak değerlendirilebilir ve doğrulanabilir bir çıktısı olmasını istiyorum.

Her aşama için aşağıdaki noktaları belirt.

- Amaç

- Kapsam

- Ön koşullar

- Beklenen çıktı

- Kritik kararlar

- Doğrulama yöntemi

- Tamamlanma kriterleri

- Olası riskler

Kritik teknik riskleri geliştirme sürecinin sonuna bırakmayalım.

Frontend, backend, AI entegrasyonu, test ve dokümantasyon çalışmalarının dengeli ilerlemesini sağlayalım.

Bonus özellikleri çekirdek gereksinimlerden ayrı tut. Bir özelliğin geliştirilmesinin getireceği değer ile oluşturacağı karmaşıklığı ve zaman maliyetini birlikte değerlendir.

Teslim öncesinde temiz bir ortamda kurulum, uçtan uca doğrulama, dokümantasyon kontrolü ve session kayıtlarının incelenmesi için yeterli zaman ayıralım.

## İlk Aşamanın Sınırları

Bu aşamada teknoloji stack'ini kesinleştirmeyelim. Henüz detaylı mimari tasarıma, database schema tasarımına, API contract'larına veya implementasyona geçmeyelim.

Önce problemi doğru anladığımızdan, gereksinimlerin kapsamını belirlediğimizden ve birlikte nasıl çalışacağımız konusunda anlaştığımızdan emin olalım.

Analizinin sonunda benim karar vermem gereken konuları önem sırasına göre listele. Şu anda cevaplanması gereken sorularla ilerleyen aşamalarda cevaplanabilecek soruları birbirinden ayır.

Birbirine bağımlı kararları doğru sırayla ele alalım. Henüz yeterli bilgiye sahip olmadığımız konularda erken karar vermeyelim.

Gereksiz teorik açıklamalardan, genel geçer best practice listelerinden ve case ile doğrudan ilişkisi olmayan önerilerden kaçın.

Her şeyi tek seferde çözmeye çalışma. Konuları aşama aşama tartışarak ilerleyeceğiz.

İlk analizini Türkçe olarak gerçekleştir. Teknik terminolojiyi gerektiğinde İngilizce kullanabilirsin.

Analizini tamamladıktan sonra herhangi bir dosya oluşturmadan veya değişiklik yapmadan benim değerlendirmemi bekle.
