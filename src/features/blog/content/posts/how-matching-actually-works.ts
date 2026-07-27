import type { Post } from "../types";

export const post: Post = {
  slug: "how-matching-actually-works",
  category: "starting",
  author: "leila",
  publishedAt: "2026-01-22",
  cover: { motif: "star", tone: "sage" },

  en: {
    title: "How we decide which therapists to show you",
    excerpt:
      "Matching sounds like a black box, so here is the mechanism in plain terms — including the part that is deliberately not automated.",
    body: [
      {
        type: "p",
        text: "People are reasonably suspicious of the word matching. It implies an algorithm deciding something important about your care with no visibility into how. So it is worth setting out what actually happens between finishing the intake and seeing three names.",
      },
      {
        type: "h2",
        text: "Step one: the filter, which is not a judgement call",
      },
      {
        type: "p",
        text: "Before anything else, the list is cut down by rules. A therapist can only be shown to you if they hold a licence valid where you are living, if their registration is current and verified, if the presenting concern is within their scope of practice, and if they have real availability in your time zone.",
      },
      {
        type: "p",
        text: "This step is ordinary, deterministic code, and it is written that way on purpose. Licensing and safety are not questions with a most-likely answer — they are yes or no, they must give the same result every time, and they must be auditable afterwards. Nothing statistical gets a vote here.",
      },
      {
        type: "h2",
        text: "Step two: ordering what is left",
      },
      {
        type: "p",
        text: "Only the therapists who already passed that filter are then ranked, on the things that make a first session feel possible:",
      },
      {
        type: "list",
        items: [
          "Language and dialect, including Dari and regional Persian, and whether you would rather work in English about certain subjects.",
          "Clinical focus against what you described — grief, anxiety, family conflict, migration adjustment, trauma.",
          "Lived context: therapists who have worked extensively with diaspora clients, or who left themselves.",
          "Practical fit: your budget band, and hours that work in your week rather than in theory.",
          "Preferences you set explicitly, including therapist gender, which for many clients is the deciding factor and is treated as a hard constraint rather than a weighting.",
        ],
      },
      {
        type: "p",
        text: "The ranking is a shortlist, not a verdict. You see the reasoning next to each name, and you can ignore all of it and pick the third person because you liked how they wrote about their work. That is a legitimate way to choose.",
      },
      {
        type: "callout",
        title: "Where AI is used, and where it is not",
        text: "A language model helps order an already-safe shortlist and phrase why each therapist is being suggested. It cannot add a therapist who failed the licensing filter, it cannot see your identity, and it makes no clinical decisions. Anything with consequences — who is allowed to treat you, what happens if crisis language appears — runs in reviewable code.",
      },
      {
        type: "h2",
        text: "The intro conversation is the real test",
      },
      {
        type: "p",
        text: "No amount of data predicts the thing that matters most, which is whether you feel able to be honest with this specific person. That is why every match ends in a free fifteen-minute conversation rather than a booking. Meet two if you are unsure. Comparing is not rude; it is how most people end up somewhere good.",
      },
      {
        type: "h2",
        text: "Changing your mind",
      },
      {
        type: "p",
        text: "You can switch therapists at any point, and you do not need a reason or a difficult conversation to do it. With your consent a short handover can be passed on so you are not starting from the beginning; without it, nothing moves. Roughly one client in five changes after the first month, and it is not a failure of the process — it is the process working.",
      },
    ],
  },

  fa: {
    title: "چطور تصمیم می‌گیریم کدام درمانگران را به شما نشان دهیم",
    excerpt:
      "«همراه‌سازی» شبیه جعبهٔ سیاه به نظر می‌رسد؛ اینجا سازوکارش را ساده توضیح می‌دهیم — از جمله بخشی که عمداً خودکار نشده است.",
    body: [
      {
        type: "p",
        text: "بدگمانی به واژهٔ «همراه‌سازی» بجاست. این واژه یعنی الگوریتمی دربارهٔ چیزی مهم در مراقبت از تو تصمیم می‌گیرد، بی‌آنکه ببینی چگونه. پس ارزشش را دارد که روشن کنیم میان پایانِ پرسش‌نامه و دیدنِ سه نام، دقیقاً چه اتفاقی می‌افتد.",
      },
      {
        type: "h2",
        text: "گام یکم: پالایش، که مسئلهٔ سلیقه نیست",
      },
      {
        type: "p",
        text: "پیش از هر چیز، فهرست با قاعده کوتاه می‌شود. درمانگر تنها زمانی به تو نشان داده می‌شود که مجوز معتبر در محل زندگی‌ات داشته باشد، ثبتش به‌روز و تأییدشده باشد، موضوعی که مطرح کرده‌ای در حیطهٔ تخصصش باشد، و در منطقهٔ زمانی تو زمان واقعاً خالی داشته باشد.",
      },
      {
        type: "p",
        text: "این گام، کدِ معمولی و قطعی است و عمداً همین‌طور نوشته شده. مجوز و ایمنی پرسش‌هایی نیستند که «محتمل‌ترین پاسخ» داشته باشند — بله یا خیرند، باید هر بار یک نتیجه بدهند، و باید بعداً قابل بازبینی باشند. هیچ چیزِ آماری اینجا حق رأی ندارد.",
      },
      {
        type: "h2",
        text: "گام دوم: مرتب‌کردن آنچه باقی مانده",
      },
      {
        type: "p",
        text: "تنها درمانگرانی که از آن پالایه گذشته‌اند، بر پایهٔ چیزهایی رتبه‌بندی می‌شوند که جلسهٔ اول را ممکن حس می‌کنند:",
      },
      {
        type: "list",
        items: [
          "زبان و گویش، از جمله دری و لهجه‌های فارسی، و اینکه آیا ترجیح می‌دهی دربارهٔ بعضی موضوع‌ها به انگلیسی حرف بزنی.",
          "تمرکز بالینی در برابر آنچه توصیف کرده‌ای — سوگ، اضطراب، تعارض خانوادگی، سازگاری با مهاجرت، تروما.",
          "زمینهٔ زیسته: درمانگرانی که سال‌ها با مراجعان مهاجر کار کرده‌اند، یا خودشان مهاجرت کرده‌اند.",
          "تناسب عملی: بازهٔ بودجهٔ تو، و ساعت‌هایی که در هفتهٔ واقعی‌ات جواب می‌دهند، نه در نظر.",
          "ترجیح‌هایی که صریح تعیین کرده‌ای، از جمله جنسیت درمانگر، که برای بسیاری از مراجعان عامل تعیین‌کننده است و به‌جای وزن‌دهی، شرطی قطعی در نظر گرفته می‌شود.",
        ],
      },
      {
        type: "p",
        text: "این رتبه‌بندی یک فهرست کوتاه است، نه یک حکم. دلیلِ پیشنهاد را کنار هر نام می‌بینی، و می‌توانی همهٔ آن را نادیده بگیری و نفر سوم را انتخاب کنی چون از نحوهٔ نوشتنش دربارهٔ کارش خوشت آمده. این هم شیوهٔ کاملاً معتبری برای انتخاب است.",
      },
      {
        type: "callout",
        title: "هوش مصنوعی کجا به کار می‌رود و کجا نه",
        text: "یک مدل زبانی به مرتب‌کردن فهرستی که پیشاپیش ایمن شده و به بیان دلیل هر پیشنهاد کمک می‌کند. نمی‌تواند درمانگری را که از پالایهٔ مجوز رد شده اضافه کند، هویت تو را نمی‌بیند، و هیچ تصمیم بالینی نمی‌گیرد. هر چیزی که پیامد دارد — اینکه چه کسی مجاز است تو را درمان کند، یا وقتی نشانه‌های بحران دیده شود چه می‌شود — در کدی اجرا می‌شود که قابل بازبینی است.",
      },
      {
        type: "h2",
        text: "آزمون واقعی، همان گفت‌وگوی معارفه است",
      },
      {
        type: "p",
        text: "هیچ حجمی از داده نمی‌تواند مهم‌ترین چیز را پیش‌بینی کند: اینکه آیا می‌توانی با همین آدمِ مشخص صادق باشی. برای همین هر همراه‌سازی به‌جای رزرو، به یک گفت‌وگوی رایگان پانزده‌دقیقه‌ای ختم می‌شود. اگر مطمئن نیستی، با دو نفر حرف بزن. مقایسه‌کردن بی‌ادبی نیست؛ راهی است که بیشتر آدم‌ها از آن به جای خوبی می‌رسند.",
      },
      {
        type: "h2",
        text: "تغییر تصمیم",
      },
      {
        type: "p",
        text: "در هر مرحله می‌توانی درمانگرت را عوض کنی، و برای این کار نه دلیل لازم است نه گفت‌وگوی سخت. با رضایت تو خلاصه‌ای کوتاه منتقل می‌شود تا از صفر شروع نکنی؛ بدون رضایت تو، هیچ چیز جابه‌جا نمی‌شود. تقریباً از هر پنج مراجع، یک نفر پس از ماه اول تغییر می‌دهد، و این شکستِ فرایند نیست — خودِ فرایند است که دارد کار می‌کند.",
      },
    ],
  },
};
