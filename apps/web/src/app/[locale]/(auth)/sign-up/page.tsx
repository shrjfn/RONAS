import { SignUpForm } from "./sign-up-form";

export default async function SignUpPage({
  searchParams,
}: Readonly<{ searchParams: Promise<{ role?: string }> }>) {
  const { role } = await searchParams;
  return <SignUpForm initialRole={role === "therapist" ? "therapist" : "client"} />;
}
