import { Logo } from "@/components/Logo";
import { Link } from "@/i18n/routing";
import { Button } from "@/components/ui/button";
import { ArrowRight, Zap, Shield, Users, Radio, Mail, Phone, MessageSquare } from "lucide-react";
import { getTranslations } from "next-intl/server";
import { LanguageSwitcher } from "@/components/LanguageSwitcher";
import { cookies } from "next/headers";

export const dynamic = "force-dynamic";

export default async function LandingPage() {
  const t = await getTranslations("Landing");
  const nav = await getTranslations("Navigation");

  const cookieStore = await cookies();
  const isLoggedIn = !!cookieStore.get("token");

  return (
    <div className="flex flex-col min-h-screen">
      <header className="px-6 h-16 flex items-center border-b border-border/40 bg-background/95 backdrop-blur supports-[backdrop-filter]:bg-background/60 z-50 sticky top-0">
        <div className="flex items-center gap-2 font-bold text-xl tracking-tight">
          <Logo className="w-6 h-6 text-primary" />
          Vantage
        </div>
        <nav className="ml-auto flex items-center gap-4 sm:gap-6">
          <LanguageSwitcher />
          <Link href="#features" className="text-sm font-medium hover:text-primary transition-colors">
            {t("nav_features")}
          </Link>
          {isLoggedIn ? (
            <Button asChild size="sm">
              <Link href="/dashboard">{nav("dashboard")}</Link>
            </Button>
          ) : (
            <>
              <Link href="/login" className="text-sm font-medium hover:text-primary transition-colors">
                {nav("login")}
              </Link>
              <Button asChild size="sm">
                <Link href="/register">{nav("register")}</Link>
              </Button>
            </>
          )}
        </nav>
      </header>
      <main className="flex-1">
        <section className="w-full py-24 md:py-32 lg:py-48 flex items-center justify-center relative overflow-hidden">
          {/* Subtle gradient background */}
          <div className="absolute top-1/2 left-1/2 -translate-x-1/2 -translate-y-1/2 w-[800px] h-[500px] bg-primary/20 rounded-full blur-[120px] opacity-50 pointer-events-none" />

          <div className="container px-4 md:px-6 relative z-10">
            <div className="flex flex-col items-center space-y-8 text-center">
              <div className="inline-flex items-center rounded-lg bg-muted px-3 py-1 text-sm font-medium">
                🎉 {t("badge")}
              </div>
              <div className="space-y-4 max-w-[800px]">
                <h1 className="text-4xl font-extrabold tracking-tight sm:text-5xl md:text-6xl lg:text-7xl">
                  {t("title").split("。")[0]}<br className="hidden sm:inline" />
                  <span className="text-transparent bg-clip-text bg-gradient-to-r from-primary to-blue-500">
                    {t("title").split("。")[1] || t("title").split(".")[1]}
                  </span>
                </h1>
                <p className="mx-auto max-w-[700px] text-muted-foreground md:text-xl leading-relaxed">
                  {t("subtitle")}
                </p>
              </div>
              <div className="flex flex-col sm:flex-row gap-4">
                {isLoggedIn ? (
                  <>
                    <Button size="lg" className="h-12 px-8 text-base font-semibold" asChild>
                      <Link href="/dashboard">
                        WatchBot
                        <ArrowRight className="ml-2 w-5 h-5" />
                      </Link>
                    </Button>
                    <Button size="lg" variant="secondary" className="h-12 px-8 text-base font-semibold bg-white text-black hover:bg-gray-200" asChild>
                      <Link href="/dashboard/newsbot">
                        NewsBot
                        <ArrowRight className="ml-2 w-5 h-5" />
                      </Link>
                    </Button>
                  </>
                ) : (
                  <>
                    <Button size="lg" className="h-12 px-8 text-base font-semibold" asChild>
                      <Link href="/register?service=watchbot">
                        {t("cta_start")} (WatchBot)
                        <ArrowRight className="ml-2 w-5 h-5" />
                      </Link>
                    </Button>
                    <Button size="lg" variant="secondary" className="h-12 px-8 text-base font-semibold bg-white text-black hover:bg-gray-200" asChild>
                      <Link href="/register?service=newsbot">
                        {t("cta_start")} (NewsBot)
                        <ArrowRight className="ml-2 w-5 h-5" />
                      </Link>
                    </Button>
                  </>
                )}
                <Button size="lg" variant="outline" className="h-12 px-8 text-base font-semibold" asChild>
                  <Link href="https://github.com/RobinCoderZhao/devkit-suite">{t("cta_github")}</Link>
                </Button>
              </div>
            </div>
          </div>
        </section>

        <section id="features" className="w-full py-20 bg-muted/50">
          <div className="container px-4 md:px-6">
            <div className="grid gap-12 lg:grid-cols-3">
              <div className="space-y-4">
                <div className="w-12 h-12 rounded-lg bg-primary/10 flex items-center justify-center text-primary">
                  <Zap className="w-6 h-6" />
                </div>
                <h3 className="text-xl font-bold">{t("feature1_title")}</h3>
                <p className="text-muted-foreground">{t("feature1_desc")}</p>
              </div>
              <div className="space-y-4">
                <div className="w-12 h-12 rounded-lg bg-primary/10 flex items-center justify-center text-primary">
                  <Radio className="w-6 h-6" />
                </div>
                <h3 className="text-xl font-bold">{t("feature2_title")}</h3>
                <p className="text-muted-foreground">{t("feature2_desc")}</p>
              </div>
              <div className="space-y-4">
                <div className="w-12 h-12 rounded-lg bg-primary/10 flex items-center justify-center text-primary">
                  <Shield className="w-6 h-6" />
                </div>
                <h3 className="text-xl font-bold">{t("feature3_title")}</h3>
                <p className="text-muted-foreground">{t("feature3_desc")}</p>
              </div>
              <div className="space-y-4">
                <div className="w-12 h-12 rounded-lg bg-primary/10 flex items-center justify-center text-primary">
                  <Users className="w-6 h-6" />
                </div>
                <h3 className="text-xl font-bold">{t("feature4_title")}</h3>
                <p className="text-muted-foreground">{t("feature4_desc")}</p>
              </div>
            </div>
          </div>
        </section>

        <section id="contact" className="w-full py-20 bg-background border-t">
          <div className="container px-4 md:px-6">
            <div className="flex flex-col items-center justify-center space-y-4 text-center">
              <div className="space-y-2">
                <h2 className="text-3xl font-bold tracking-tighter sm:text-4xl">{t("contact_title")}</h2>
                <p className="max-w-[600px] text-muted-foreground md:text-xl/relaxed lg:text-base/relaxed xl:text-xl/relaxed">
                  {t("contact_desc")}
                </p>
              </div>
              <div className="mx-auto grid max-w-sm gap-6 mt-8 sm:max-w-4xl sm:grid-cols-3">
                <div className="flex flex-col items-center space-y-2 p-4 border rounded-lg shadow-sm bg-card text-card-foreground">
                  <Phone className="h-6 w-6 text-primary mb-2" />
                  <h3 className="font-semibold">{t("contact_phone")}</h3>
                  <a href="tel:+8613100000000" className="text-sm text-muted-foreground hover:text-primary transition-colors">+86 131 0000 0000</a>
                </div>
                <div className="flex flex-col items-center space-y-2 p-4 border rounded-lg shadow-sm bg-card text-card-foreground">
                  <Mail className="h-6 w-6 text-primary mb-2" />
                  <h3 className="font-semibold">{t("contact_email")}</h3>
                  <a href="mailto:support@vantage.com" className="text-sm text-muted-foreground hover:text-primary transition-colors">support@vantage.com</a>
                </div>
                <div className="flex flex-col items-center space-y-2 p-4 border rounded-lg shadow-sm bg-card text-card-foreground">
                  <MessageSquare className="h-6 w-6 text-primary mb-2" />
                  <h3 className="font-semibold">{t("contact_wechat")}</h3>
                  <p className="text-sm text-muted-foreground">Vantage_Support</p>
                </div>
              </div>
            </div>
          </div>
        </section>
      </main>
      <footer className="w-full flex-col sm:flex-row py-6 shrink-0 items-center justify-center px-4 md:px-6 border-t flex">
        <p className="text-sm text-muted-foreground">
          © {new Date().getFullYear()} Vantage. All rights reserved.
        </p>
      </footer>
    </div>
  );
}
