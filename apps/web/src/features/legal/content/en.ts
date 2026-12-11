import type { LegalDoc, LegalSlug } from "./types";

// DRAFT for counsel. Facts here are taken from what the code does as of the
// consent version in the API; anything that is a business or legal decision is
// marked as open rather than guessed.
export const en: Record<LegalSlug, LegalDoc> = {
  privacy: {
    title: "Privacy notice",
    lede: "What RONAS collects, why, who helps us process it, how long we keep it, and the rights you have.",
    sections: [
      {
        heading: "Who is responsible",
        body: [
          "The controller of your personal data is the operator of RONAS named in the imprint: {operator}. You can reach us at {email}.",
          "Data-protection officer: {dpo}.",
        ],
      },
      {
        heading: "What we collect",
        items: [
          "Account: your name, email address, password (stored only as a one-way hash), and, if you turn it on, your two-step verification secret.",
          "Profile: your time zone, language, the concerns you choose, preferred dialect, budget tier, and an optional phone number.",
          "Health information you choose to share: your intake note, messages to our care team, mood check-ins and goals, and reports. These are encrypted before they are stored.",
          "Sessions: bookings, their times and status, and the price and payment status. Video sessions are not recorded.",
          "Payments: handled by our payment providers. We store a reference to the payment, never your card details.",
          "Technical: the cookies that keep you signed in (see below) and server logs that record a request id, route, status and duration, without your name, email, IP address, or anything you wrote.",
        ],
      },
      {
        heading: "Why we use it, and our legal basis",
        items: [
          "To provide the service you signed up for (accounts, matching, booking, video sessions, payments, reminders): performance of our contract with you (GDPR Art. 6(1)(b)).",
          "Information about your health: only with your explicit consent (GDPR Art. 9(2)(a)), which you give separately and can withdraw at any time in Your data. Withdrawing stops new health information being stored; it does not affect what was lawful before.",
          "To keep records that tax and accounting law requires: legal obligation (Art. 6(1)(c)).",
          "To keep the service secure, for example limiting sign-in attempts: our legitimate interest in protecting accounts (Art. 6(1)(f)).",
        ],
      },
      {
        heading: "Automated screening and matching",
        body: [
          "When you write free text (your intake note, a message, or a report), it is screened for signs of crisis, first by keyword and then by an AI model from Anthropic. A flag never blocks what you wrote: it opens a follow-up that a person on our team handles. The screen is set to flag when unsure.",
          "To suggest therapists, we first filter by fixed rules (approved therapists, your dialect, your budget). An AI model may then reorder that list using the concerns you chose and the therapists' public profiles. It receives no name, email, or free text from you. Neither step makes a decision with legal or similarly significant effect on you; you choose your therapist.",
        ],
      },
      {
        heading: "Who helps us process data",
        body: ["We use these providers. Each processes data only for us, under a data-processing agreement."],
        table: {
          head: ["Provider", "Purpose", "Data", "Location"],
          rows: [
            ["Hosting: {hosting}", "Servers and database", "All data above", "{hostingRegion}"],
            ["Cloudflare", "Network delivery and protection", "Requests, IP address", "Global"],
            ["Daily.co", "Video sessions", "Session room, display name, audio and video in transit (not recorded)", "USA"],
            ["Stripe", "Card payments", "Payment details, email", "USA / EU"],
            ["PayPal", "PayPal payments, if you choose them", "Payment details, email", "EU / USA"],
            ["Resend", "Email", "Email address, message (times and links only, never clinical content)", "USA"],
            ["Twilio", "Text messages, only if you add a phone number", "Phone number, reminder text (times and links only)", "USA"],
            ["Anthropic", "Crisis screening and match ordering (see above)", "Free text you write; concern categories", "USA"],
            ["Google, Microsoft", "Calendar sync, only if you connect a calendar", "Session times, titled “RONAS session” with no clinical detail", "USA / EU"],
          ],
        },
      },
      {
        heading: "Transfers outside the EU",
        body: [
          "Some providers above process data in the USA. Where they do, we rely on the EU–US Data Privacy Framework where the provider is certified, or on the European Commission's standard contractual clauses. You can ask us for a copy of the safeguards.",
        ],
      },
      {
        heading: "How long we keep it",
        items: [
          "While your account is open, we keep your data so the service works.",
          "When you delete your account, we erase your health information (intake note, messages, mood, goals, reports), your profile details, sign-in data, and calendar connections at once, and replace your name and email with a placeholder.",
          "Booking and payment records are kept, without your name or contact details, for as long as tax and accounting law requires.",
          "Server logs are kept for {logRetention}.",
        ],
      },
      {
        heading: "Your rights",
        body: [
          "You can ask to access, correct, delete, or receive a copy of your data, to restrict or object to its processing, and to withdraw consent at any time. Download your data and delete your account yourself in Your data, or write to {email}. We answer within one month.",
          "You may also complain to a data-protection supervisory authority, in particular in the EU country where you live or work, or where we are established.",
        ],
      },
      {
        heading: "Cookies",
        body: [
          "We use only cookies that the service needs: two that keep you signed in (ronas_access and ronas_refresh), one that remembers your language, and a short-lived one during calendar connection. We use no advertising or analytics cookies, so we do not ask for cookie consent.",
        ],
      },
      {
        heading: "Age",
        body: ["RONAS is for adults. You must be 18 or older to create an account."],
      },
      {
        heading: "Changes",
        body: [
          "When this notice changes in a way that affects your consent, we will ask you again before relying on it. The version you agreed to is stored with your consent.",
        ],
      },
    ],
  },
  terms: {
    title: "Terms of use",
    lede: "The agreement between you and RONAS when you use the service.",
    sections: [
      {
        heading: "The service",
        body: [
          "RONAS connects adults with Persian-speaking therapists for online sessions, and offers scheduling, payments, and a care-team inbox between sessions. It is operated by {operator}.",
        ],
      },
      {
        heading: "Not an emergency service",
        body: [
          "RONAS is not a crisis or emergency service. Therapists and the care team are not available around the clock, and messages are not read in real time. If you or someone else is in danger, call your local emergency number or use the lines on our Urgent help page.",
        ],
      },
      {
        heading: "Who can use RONAS",
        body: ["You must be 18 or older and give accurate information when you sign up. One person, one account."],
      },
      {
        heading: "Your account",
        body: [
          "Keep your password private. Turn on two-step verification to protect your account. Tell us at {email} if you think someone else has used it.",
        ],
      },
      {
        heading: "Sessions and payment",
        body: [
          "The price of a session is shown before you pay, and is the amount you are charged. Our cancellation and refund policy is {refundPolicy}.",
        ],
      },
      {
        heading: "Therapists",
        body: [
          "Every therapist goes through our vetting steps before seeing clients. The therapeutic relationship and the care you receive are between you and your therapist.",
        ],
      },
      {
        heading: "Fair use",
        body: [
          "Do not use RONAS to harass anyone, to share content that is unlawful, or to try to reach data that is not yours. We may suspend an account that does.",
        ],
      },
      {
        heading: "Ending",
        body: [
          "You can delete your account at any time in Your data. What happens to your data is explained in the privacy notice.",
        ],
      },
      {
        heading: "Liability and law",
        body: ["{liabilityAndLaw}"],
      },
      {
        heading: "Changes",
        body: ["We will tell you before these terms change in a way that affects you."],
      },
    ],
  },
  contact: {
    title: "Contact us",
    lede: "How to reach the RONAS team, and who is responsible for clinical care.",
    sections: [
      {
        heading: "Not for emergencies",
        body: [
          "This page and our inbox are not for emergencies, and messages are not read around the clock. If you or someone else is in danger, call your local emergency number now, or open Urgent help at the bottom of any page.",
        ],
      },
      {
        heading: "Support",
        body: [
          "For questions about your account, sessions, or payments, write to {supportEmail}. We answer within {supportResponseTime}.",
          "If you are signed in as a client, you can also message our care team from your dashboard.",
        ],
      },
      {
        heading: "Clinical lead",
        body: [
          "Clinical care at RONAS is overseen by {clinicalLeadName}, {clinicalLeadCredentials}. The clinical lead sets our safety procedures, oversees how therapists are vetted, and handles clinical complaints.",
        ],
      },
      {
        heading: "Complaints",
        body: [
          "If something went wrong in your care or with our service, write to {supportEmail} with the subject “Complaint”. We confirm we received it and tell you who is handling it.",
          "If you are not satisfied with our answer, you can also contact the professional body that licensed your therapist, or a data-protection authority about your personal data.",
        ],
      },
      {
        heading: "Your personal data",
        body: ["For questions about your personal data, write to our data-protection contact: {dpo}. You can also download or delete your data yourself under Settings."],
      },
      {
        heading: "Who we are",
        body: ["{operator}, {address}."],
      },
    ],
  },
  imprint: {
    title: "Imprint",
    lede: "Who operates RONAS.",
    sections: [
      {
        heading: "Operator",
        items: [
          "Name: {operator}",
          "Address: {address}",
          "Email: {email}",
          "Register: {register}",
          "VAT id: {vatId}",
          "Responsible for content: {representative}",
        ],
      },
    ],
  },
};
