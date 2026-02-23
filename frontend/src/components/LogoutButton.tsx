"use client";

import { LogOut } from "lucide-react";
import { useRouter } from "@/i18n/routing";
import { useTranslations } from "next-intl";

export function LogoutButton() {
    const router = useRouter();
    const t = useTranslations("Settings"); // fallback or if there's a specific namespace

    const handleLogout = async () => {
        try {
            await fetch("/api/auth/logout", { method: "POST" });
            router.push("/login");
        } catch (e) {
            console.error("Logout failed:", e);
        }
    };

    return (
        <button
            onClick={handleLogout}
            className="flex items-center gap-2 px-2 py-2 text-sm font-medium rounded-md hover:bg-muted/60 transition-colors w-full text-left text-muted-foreground hover:text-foreground"
        >
            <LogOut className="w-4 h-4" />
            {t("logout") || "Log Out"}
        </button>
    );
}
