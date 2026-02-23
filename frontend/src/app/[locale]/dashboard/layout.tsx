import { Logo } from "@/components/Logo";
import { Link } from "@/i18n/routing";
import { Settings, LayoutDashboard, Newspaper } from "lucide-react";
import { LanguageSwitcher } from "@/components/LanguageSwitcher";
import { LogoutButton } from "@/components/LogoutButton";
import { useTranslations } from "next-intl";

export default function DashboardLayout({
    children,
}: {
    children: React.ReactNode;
}) {
    const t = useTranslations("Settings");

    return (
        <div className="flex min-h-screen">
            {/* Sidebar */}
            <aside className="w-64 border-r bg-muted/30 p-4 flex flex-col gap-6 sticky top-0 h-screen">
                <Link href="/" className="flex items-center gap-2 font-bold text-xl px-2">
                    <Logo className="w-6 h-6 text-primary" />
          Vantage
                </Link>
                <nav className="flex flex-col gap-2 flex-1">
                    <Link href="/dashboard" className="flex items-center gap-2 px-2 py-2 text-sm font-medium rounded-md hover:bg-muted/60 transition-colors">
                        <LayoutDashboard className="w-4 h-4" />
                        WatchBot
                    </Link>
                    <Link href="/dashboard/newsbot" className="flex items-center gap-2 px-2 py-2 text-sm font-medium rounded-md hover:bg-muted/60 transition-colors">
                        <Newspaper className="w-4 h-4" />
                        NewsBot
                    </Link>
                    <Link href="/dashboard/settings" className="flex items-center gap-2 px-2 py-2 text-sm font-medium rounded-md hover:bg-muted/60 transition-colors mt-auto">
                        <Settings className="w-4 h-4" />
                        {t("title")}
                    </Link>
                </nav>
                <div className="border-t pt-4 flex flex-col gap-2">
                    <LanguageSwitcher />
                    <LogoutButton />
                </div>
            </aside>

            {/* Main Content */}
            <main className="flex-1 overflow-auto bg-background p-8">
                {children}
            </main>
        </div>
    );
}
