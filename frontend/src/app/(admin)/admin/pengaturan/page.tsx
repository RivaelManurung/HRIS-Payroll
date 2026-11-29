"use client";

import { Suspense } from "react";
import { UrlTabs } from "@/components/app/url-tabs";
import { TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { CompanyTab } from "@/components/app/settings/company-tab";
import { ParametersTab } from "@/components/app/settings/parameters-tab";
import { RatesTab } from "@/components/app/settings/rates-tab";
import { LeaveTab } from "@/components/app/settings/leave-tab";
import { TemplatesTab } from "@/components/app/settings/templates-tab";
import { SecurityTab } from "@/components/app/settings/security-tab";

const VALID_TABS = ["company", "payroll", "rates", "leave", "templates", "security"] as const;

function Content() {
  return (
    <div className="w-full space-y-4">
      <h2 className="text-xl font-semibold tracking-tight text-foreground">Pengaturan</h2>
      <UrlTabs values={VALID_TABS}>
        <TabsList>
          <TabsTrigger value="company">Profil perusahaan</TabsTrigger>
          <TabsTrigger value="payroll">Parameter payroll</TabsTrigger>
          <TabsTrigger value="rates">Tarif regulasi</TabsTrigger>
          <TabsTrigger value="leave">Jenis cuti</TabsTrigger>
          <TabsTrigger value="templates">Templat dokumen</TabsTrigger>
          <TabsTrigger value="security">Akses & keamanan</TabsTrigger>
        </TabsList>

        <TabsContent value="company" className="mt-4">
          <CompanyTab />
        </TabsContent>
        <TabsContent value="payroll" className="mt-4">
          <ParametersTab />
        </TabsContent>
        <TabsContent value="rates" className="mt-4">
          <RatesTab />
        </TabsContent>
        <TabsContent value="leave" className="mt-4">
          <LeaveTab />
        </TabsContent>
        <TabsContent value="templates" className="mt-4">
          <TemplatesTab />
        </TabsContent>
        <TabsContent value="security" className="mt-4">
          <SecurityTab />
        </TabsContent>
      </UrlTabs>
    </div>
  );
}

export default function SettingsHubPage() {
  return (
    <Suspense fallback={null}>
      <Content />
    </Suspense>
  );
}
