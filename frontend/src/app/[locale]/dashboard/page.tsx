"use client";

import { useEffect, useState } from "react";
import { Link } from "@/i18n/routing";
import { ArrowRight, AlertTriangle, ShieldCheck, Activity, Globe, Settings, HelpCircle, Link as LinkIcon, CheckCircle2, Circle, Loader2 } from "lucide-react";
import { Card, CardContent, CardDescription, CardFooter, CardHeader, CardTitle } from "@/components/ui/card";
import { Tooltip, TooltipContent, TooltipProvider, TooltipTrigger } from "@/components/ui/tooltip";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle, DialogTrigger, DialogFooter } from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { useTranslations } from "next-intl";
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger, DropdownMenuSeparator } from "@/components/ui/dropdown-menu";
import { MoreHorizontal, Trash, Route } from "lucide-react";

interface TrackedURL {
    id: number;
    url: string;
}

interface DashboardCompetitor {
    id: number;
    name: string;
    domain: string;
    pages_tracked: number;
    tracked_urls: TrackedURL[];
    latest_change_time: string | null;
    latest_severity: string;
    recent_alert_snippet: string;
}

interface DashboardData {
    competitors: DashboardCompetitor[];
    plan: string;
    max_competitors: number;
}

export default function DashboardPage() {
    const t = useTranslations("WatchBot");
    const [data, setData] = useState<DashboardData | null>(null);
    const [loading, setLoading] = useState(true);
    const [isAddOpen, setIsAddOpen] = useState(false);
    const [addPrompt, setAddPrompt] = useState("");
    const [addLoading, setAddLoading] = useState(false);

    // Agentic Discovery States
    const [step, setStep] = useState<"input" | "discovering" | "suggestions">("input");
    const [discoveryLogs, setDiscoveryLogs] = useState<string[]>([]);
    const [agentSuggestions, setAgentSuggestions] = useState<any[]>([]);
    const [selectedSuggestions, setSelectedSuggestions] = useState<Set<string>>(new Set());
    const [discoveredName, setDiscoveredName] = useState<string>("");
    const [manageComp, setManageComp] = useState<DashboardCompetitor | null>(null);
    const [newUrl, setNewUrl] = useState("");
    const [newUrlLoading, setNewUrlLoading] = useState(false);

    const fetchDashboard = () => {
        fetch("/api/watchbot/dashboard", {
            credentials: "include", // send JWT cookie
        })
            .then((res) => res.json())
            .then((json) => {
                setData(json);
                setLoading(false);
            })
            .catch((err) => {
                console.error(err);
                setLoading(false);
            });
    };

    useEffect(() => {
        fetchDashboard();
    }, []);

    useEffect(() => {
        if (!isAddOpen) {
            setStep("input");
            setAddPrompt("");
            setDiscoveryLogs([]);
            setAgentSuggestions([]);
            setSelectedSuggestions(new Set());
        }
    }, [isAddOpen]);

    const handleDiscover = async (e: React.FormEvent) => {
        e.preventDefault();
        if (!addPrompt) return;
        setStep("discovering");
        setDiscoveryLogs([`[0.1s] 🔍 Intent recognition started: ${addPrompt}`]);

        try {
            // Step 1: Resolve NLP prompt
            const resolveRes = await fetch("/api/watchbot/agent/resolve", {
                method: "POST",
                headers: { "Content-Type": "application/json" },
                body: JSON.stringify({ prompt: addPrompt }),
                credentials: "include"
            });
            const resolvedData = await resolveRes.json();

            if (!resolveRes.ok || resolvedData.error) {
                alert(resolvedData.error || "Failed to resolve intent");
                setStep("input");
                return;
            }

            const name = resolvedData.name;
            const url = resolvedData.urls && resolvedData.urls.length > 0 ? resolvedData.urls[0] : "";

            if (!url) {
                alert("Could not automatically find a domain for " + name);
                setStep("input");
                return;
            }

            const domain = new URL(url).hostname;
            setDiscoveryLogs(prev => [...prev, `[0.8s] 🕸️ Domain identified: ${domain}. Dispatching concurrent Brave Agent searches...`]);

            // Simulate loading logs
            setTimeout(() => {
                setDiscoveryLogs(prev => [...prev, `[1.5s] 🧠 AI 大模型正在深度解析并提取高商业价值的情报页面...`]);
            }, 1000);

            // Step 2: Discover targets
            const discoverRes = await fetch("/api/watchbot/agent/discover", {
                method: "POST",
                headers: { "Content-Type": "application/json" },
                body: JSON.stringify({ domain, name: name }),
                credentials: "include"
            });
            const discoverData = await discoverRes.json();

            if (!discoverRes.ok || !discoverData.suggestions) {
                alert(discoverData.error || "Failed to discover targets");
                setStep("input");
                return;
            }

            setAgentSuggestions(discoverData.suggestions);
            setDiscoveredName(discoverData.name || addPrompt.split(" ")[0]);
            setSelectedSuggestions(new Set(discoverData.suggestions.map((s: any) => s.url)));
            setStep("suggestions");

        } catch (e) {
            console.error(e);
            alert("Network error.");
            setStep("input");
        }
    };

    const handleConfirmTracking = async () => {
        if (selectedSuggestions.size === 0) return;
        setAddLoading(true);

        try {
            const selectedArr = agentSuggestions.filter(s => selectedSuggestions.has(s.url));
            if (selectedArr.length === 0) return;

            const firstTarget = selectedArr[0];
            const domain = new URL(firstTarget.url).hostname;
            const compName = discoveredName || domain;

            const createRes = await fetch("/api/watchbot/competitors", {
                method: "POST",
                headers: { "Content-Type": "application/json" },
                body: JSON.stringify({ name: compName, domain, url: firstTarget.url, page_type: firstTarget.category }),
                credentials: "include"
            });

            if (!createRes.ok) {
                const errData = await createRes.json();
                alert(errData.error || "Failed to add competitor.");
                setAddLoading(false);
                return;
            }

            const createData = await createRes.json();
            const compId = createData.comp_id;

            for (let i = 1; i < selectedArr.length; i++) {
                const target = selectedArr[i];
                await fetch(`/api/watchbot/competitor/${compId}/urls`, {
                    method: "POST",
                    headers: { "Content-Type": "application/json" },
                    body: JSON.stringify({ url: target.url, page_type: target.category }),
                    credentials: "include"
                });
            }

            setIsAddOpen(false);
            fetchDashboard();
        } catch (e) {
            console.error(e);
            alert("Error adding selected targets.");
        } finally {
            setAddLoading(false);
        }
    };

    const handleDeleteCompetitor = async (id: number) => {
        if (!confirm(t("confirm_delete") || "Are you sure you want to delete this competitor?")) return;
        try {
            const res = await fetch(`/api/watchbot/competitor/${id}`, { method: "DELETE", credentials: "include" });
            if (res.ok) {
                fetchDashboard();
            } else {
                alert("Failed to delete competitor");
            }
        } catch (e) { console.error(e); }
    };

    const handleDeleteUrl = async (compId: number, pageId: number) => {
        try {
            const res = await fetch(`/api/watchbot/competitor/${compId}/pages/${pageId}`, { method: "DELETE", credentials: "include" });
            if (res.ok) {
                fetchDashboard();
                if (manageComp) {
                    setManageComp({
                        ...manageComp,
                        tracked_urls: manageComp.tracked_urls.filter(u => u.id !== pageId)
                    });
                }
            } else {
                alert("Failed to delete URL");
            }
        } catch (e) { console.error(e); }
    };

    const handleAddUrl = async (e: React.FormEvent) => {
        e.preventDefault();
        if (!manageComp || !newUrl) return;
        setNewUrlLoading(true);

        try {
            // 1. Analyze
            const analyzeRes = await fetch(`/api/watchbot/competitor/${manageComp.id}/urls/analyze`, {
                method: "POST",
                headers: { "Content-Type": "application/json" },
                body: JSON.stringify({ url: newUrl }),
                credentials: "include"
            });
            const analyzeData = await analyzeRes.json();

            if (!analyzeData.valid) {
                alert(analyzeData.error || "URL is not reachable");
                setNewUrlLoading(false);
                return;
            }

            if (!analyzeData.llm_valuable) {
                const proceed = confirm(`⚠️ ${analyzeData.llm_reason || "这似乎是一个缺乏动态数据的静态页面，没有监控价值，确定要纳入监控吗？"}`);
                if (!proceed) {
                    setNewUrlLoading(false);
                    return;
                }
            }

            // 2. Add
            const addRes = await fetch(`/api/watchbot/competitor/${manageComp.id}/urls`, {
                method: "POST",
                headers: { "Content-Type": "application/json" },
                body: JSON.stringify({ url: newUrl }),
                credentials: "include"
            });

            if (addRes.ok) {
                setNewUrl("");
                fetchDashboard();
                setManageComp(null);
            } else {
                const errData = await addRes.json();
                alert(errData.error || "Failed to add URL");
            }
        } catch (e) { console.error(e); }
        finally { setNewUrlLoading(false); }
    };

    if (loading) {
        return <div className="text-center p-12 text-muted-foreground animate-pulse">{t("loading")}</div>;
    }

    const competitors = data?.competitors || [];

    return (
        <div className="space-y-8">
            <div className="flex flex-col sm:flex-row sm:items-center justify-between gap-4">
                <div>
                    <h1 className="text-3xl font-bold tracking-tight flex items-center gap-2">
                        {t("title")}
                        <TooltipProvider delayDuration={100}>
                            <Tooltip>
                                <TooltipTrigger asChild>
                                    <HelpCircle className="w-5 h-5 text-muted-foreground hover:text-primary transition-colors cursor-help" />
                                </TooltipTrigger>
                                <TooltipContent side="right" className="max-w-xs text-sm">
                                    <p>{t("tooltip")}</p>
                                </TooltipContent>
                            </Tooltip>
                        </TooltipProvider>
                    </h1>
                    <p className="text-muted-foreground mt-2">
                        {t("subtitle")}
                    </p>
                </div>
                <div className="flex items-center gap-4">
                    <div className="text-sm font-medium text-muted-foreground">
                        {t("quota")}: <span className="text-foreground">{competitors.length} / {data?.max_competitors || 2}</span>
                    </div>
                    <Dialog open={isAddOpen} onOpenChange={setIsAddOpen}>
                        <DialogTrigger asChild>
                            <Button className="gap-2">
                                <Settings className="w-4 h-4" />
                                {t("manage_competitors")}
                            </Button>
                        </DialogTrigger>
                        <DialogContent className="sm:max-w-[600px]">
                            <DialogHeader>
                                <DialogTitle>{t("add_title") || "Add Competitor Agent"}</DialogTitle>
                                <DialogDescription>{t("add_desc") || "Tell me what you want to track, and I'll find the best pages."}</DialogDescription>
                            </DialogHeader>
                            <div className="space-y-4 py-4">
                                {step === "input" && (
                                    <form onSubmit={handleDiscover} className="space-y-4">
                                        <div className="relative">
                                            <Input
                                                value={addPrompt}
                                                onChange={e => setAddPrompt(e.target.value)}
                                                placeholder={t("discover_placeholder")}
                                                required
                                                className="pr-24 py-6 text-base shadow-sm"
                                                autoFocus
                                            />
                                            <Button type="submit" className="absolute right-1 top-1 bottom-1 h-auto cursor-pointer">
                                                {t("discover_button")}
                                            </Button>
                                        </div>
                                    </form>
                                )}

                                {step === "discovering" && (
                                    <div className="p-4 bg-muted/30 border rounded-md font-mono text-sm space-y-2 text-muted-foreground transition-all">
                                        {discoveryLogs.map((log, i) => (
                                            <div key={i} className="animate-in fade-in slide-in-from-bottom-2">{log}</div>
                                        ))}
                                        <div className="flex items-center gap-2 text-primary mt-4 pt-2 border-t border-primary/10">
                                            <Loader2 className="w-4 h-4 animate-spin" />
                                            <span>Agent is working...</span>
                                        </div>
                                    </div>
                                )}

                                {step === "suggestions" && (
                                    <div className="space-y-4">
                                        <p className="text-sm font-medium">Found {agentSuggestions.length} high-value targets. Select what to track:</p>
                                        <div className="max-h-[300px] overflow-y-auto space-y-2 pr-2">
                                            {agentSuggestions.map(sug => {
                                                const isSelected = selectedSuggestions.has(sug.url);
                                                return (
                                                    <div
                                                        key={sug.url}
                                                        onClick={() => {
                                                            const newSet = new Set(selectedSuggestions);
                                                            if (isSelected) newSet.delete(sug.url);
                                                            else newSet.add(sug.url);
                                                            setSelectedSuggestions(newSet);
                                                        }}
                                                        className={`p-3 rounded-md border cursor-pointer transition-colors flex gap-3 ${isSelected ? 'bg-primary/5 border-primary' : 'bg-card hover:border-primary/50'}`}
                                                    >
                                                        <div className="pt-0.5">
                                                            {isSelected ? <CheckCircle2 className="w-5 h-5 text-primary" /> : <Circle className="w-5 h-5 text-muted-foreground" />}
                                                        </div>
                                                        <div className="flex-1 space-y-1 overflow-hidden">
                                                            <div className="font-medium text-sm flex items-center justify-between">
                                                                <span className="truncate">{sug.title}</span>
                                                                <span className="text-xs px-2 py-0.5 rounded-full bg-muted whitespace-nowrap ml-2">{sug.category}</span>
                                                            </div>
                                                            <div className="text-xs text-muted-foreground truncate">{sug.url}</div>
                                                            <div className="text-xs text-muted-foreground/80 mt-1 line-clamp-2">{sug.reasoning}</div>
                                                        </div>
                                                    </div>
                                                );
                                            })}
                                        </div>
                                        <DialogFooter className="pt-4 border-t">
                                            <Button type="button" variant="outline" onClick={() => setStep("input")}>Cancel</Button>
                                            <Button onClick={handleConfirmTracking} disabled={addLoading || selectedSuggestions.size === 0}>
                                                {addLoading ? <Loader2 className="w-4 h-4 animate-spin mr-2" /> : null}
                                                Start Tracking ({selectedSuggestions.size})
                                            </Button>
                                        </DialogFooter>
                                    </div>
                                )}
                            </div>
                        </DialogContent>
                    </Dialog>
                </div>
            </div>

            {competitors.length === 0 ? (
                <Card className="flex flex-col items-center justify-center min-h-[400px] border-dashed p-8">
                    <CardHeader className="text-center w-full max-w-md shrink-0">
                        <CardTitle className="text-2xl">{t("empty.title")}</CardTitle>
                        <CardDescription className="text-base mt-2">{t("empty.desc")}</CardDescription>
                    </CardHeader>
                    <CardContent className="w-full flex justify-center shrink-0">
                        <Button size="lg" onClick={() => setIsAddOpen(true)}>
                            {t("empty.cta")}
                        </Button>
                    </CardContent>
                </Card>
            ) : (
                <div className="grid gap-6 md:grid-cols-2 xl:grid-cols-3">
                    {competitors.map((comp) => (
                        <Card key={comp.id} className="flex flex-col transition-all hover:border-primary/50 hover:shadow-md">
                            <CardHeader className="pb-4">
                                <div className="flex items-start justify-between">
                                    <div className="flex-1 mr-4">
                                        <div className="flex items-center justify-between">
                                            <CardTitle className="text-xl pl-1">{comp.name}</CardTitle>
                                            <DropdownMenu>
                                                <DropdownMenuTrigger asChild>
                                                    <Button variant="ghost" size="icon" className="h-8 w-8 ml-2 hover:bg-muted shrink-0 text-muted-foreground">
                                                        <MoreHorizontal className="h-4 w-4" />
                                                    </Button>
                                                </DropdownMenuTrigger>
                                                <DropdownMenuContent align="end" className="w-48">
                                                    <DropdownMenuItem onClick={() => setManageComp(comp)} className="cursor-pointer">
                                                        <Route className="mr-2 h-4 w-4 text-muted-foreground/80" />
                                                        <span>{t("manage_urls") || "Manage URLs"}</span>
                                                    </DropdownMenuItem>
                                                    <DropdownMenuSeparator />
                                                    <DropdownMenuItem onClick={() => handleDeleteCompetitor(comp.id)} className="cursor-pointer text-destructive focus:text-destructive">
                                                        <Trash className="mr-2 h-4 w-4" />
                                                        <span>{t("delete_track") || "Delete Track"}</span>
                                                    </DropdownMenuItem>
                                                </DropdownMenuContent>
                                            </DropdownMenu>
                                        </div>
                                        <CardDescription className="flex items-center gap-1 mt-1 pl-1">
                                            <Globe className="w-3 h-3" />
                                            {comp.domain}
                                        </CardDescription>
                                    </div>
                                    <div className={`px-2.5 py-1 text-xs font-semibold rounded-full border ${comp.latest_severity === 'critical' ? 'bg-destructive/10 text-destructive border-destructive/20' :
                                        comp.latest_severity === 'important' ? 'bg-orange-500/10 text-orange-500 border-orange-500/20' :
                                            'bg-muted text-muted-foreground'
                                        }`}>
                                        {comp.latest_severity ? comp.latest_severity.toUpperCase() : t("card.no_changes")}
                                    </div>
                                </div>
                            </CardHeader>
                            <CardContent className="flex-1">
                                <div className="grid grid-cols-2 gap-4 mb-4">
                                    <div className="space-y-1">
                                        <p className="text-xs font-medium text-muted-foreground">{t("card.pages_tracked")}</p>
                                        <p className="text-2xl font-bold">{comp.pages_tracked}</p>
                                    </div>
                                    <div className="space-y-1">
                                        <p className="text-xs font-medium text-muted-foreground">{t("card.activity")}</p>
                                        <div className="flex items-center gap-1 text-sm font-medium text-primary">
                                            <Activity className="w-4 h-4" />
                                            {t("card.active")}
                                        </div>
                                    </div>
                                </div>

                                {comp.tracked_urls && comp.tracked_urls.length > 0 && (
                                    <div className="mb-4 space-y-1">
                                        {comp.tracked_urls.map((tu) => (
                                            <div key={tu.id} className="flex items-center gap-1.5 text-xs text-muted-foreground">
                                                <LinkIcon className="w-3 h-3 text-primary/70 shrink-0" />
                                                <a href={tu.url} target="_blank" rel="noreferrer" className="truncate hover:underline hover:text-primary transition-colors">
                                                    {tu.url}
                                                </a>
                                            </div>
                                        ))}
                                    </div>
                                )}

                                <div className="p-3 bg-muted/50 rounded-lg text-sm">
                                    {comp.latest_change_time ? (
                                        <div className="space-y-2">
                                            <div className="flex items-center gap-2 text-xs font-medium text-muted-foreground">
                                                <AlertTriangle className="w-3.5 h-3.5" />
                                                {t("card.latest_shift")}
                                            </div>
                                            <p className="line-clamp-2 text-foreground/80 leading-relaxed font-mono">
                                                {comp.recent_alert_snippet || "Structural change detected..."}
                                            </p>
                                        </div>
                                    ) : (
                                        <div className="flex items-center gap-2 text-muted-foreground">
                                            <ShieldCheck className="w-4 h-4" />
                                            {t("card.baseline")}
                                        </div>
                                    )}
                                </div>
                            </CardContent>
                            <CardFooter className="pt-4 border-t bg-muted/10">
                                <Button variant="ghost" className="w-full justify-between" asChild>
                                    <Link href={`/dashboard/watchbot/${comp.id}`}>
                                        {t("card.view_timeline")}
                                        <ArrowRight className="w-4 h-4" />
                                    </Link>
                                </Button>
                            </CardFooter>
                        </Card>
                    ))}
                </div>
            )}

            <Dialog open={!!manageComp} onOpenChange={(open) => !open && setManageComp(null)}>
                <DialogContent>
                    <DialogHeader>
                        <DialogTitle>{t("manage_urls_title") || `Manage URLs for ${manageComp?.name}`}</DialogTitle>
                        <DialogDescription>{t("manage_urls_desc") || "Add or remove specific tracked pages for this competitor."}</DialogDescription>
                    </DialogHeader>

                    <div className="space-y-4 py-4">
                        <form onSubmit={handleAddUrl} className="flex gap-2">
                            <Input
                                value={newUrl}
                                onChange={e => setNewUrl(e.target.value)}
                                placeholder="https://..."
                                required
                            />
                            <Button type="submit" disabled={newUrlLoading}>
                                {newUrlLoading ? "..." : (t("add_url") || "Add URL")}
                            </Button>
                        </form>

                        <div className="space-y-2 mt-4 max-h-[300px] overflow-y-auto pr-1">
                            {manageComp?.tracked_urls?.length === 0 && (
                                <p className="text-sm text-muted-foreground text-center py-4">No URLs tracked. Please add one.</p>
                            )}
                            {manageComp?.tracked_urls?.map((tu) => (
                                <div key={tu.id} className="flex items-center justify-between p-2 text-sm border rounded-md group hover:border-primary/50 transition-colors bg-card">
                                    <span className="truncate flex-1 mr-4" title={tu.url}>{tu.url}</span>
                                    <Button
                                        variant="ghost"
                                        size="icon"
                                        className="h-8 w-8 text-destructive opacity-50 hover:bg-destructive/10 hover:opacity-100 transition-opacity"
                                        onClick={() => handleDeleteUrl(manageComp.id, tu.id)}
                                        title="Delete URL"
                                    >
                                        <Trash className="h-4 w-4" />
                                    </Button>
                                </div>
                            ))}
                        </div>
                    </div>
                </DialogContent>
            </Dialog>
        </div>
    );
}
