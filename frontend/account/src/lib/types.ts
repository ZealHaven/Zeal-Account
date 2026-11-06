export type Account = {
	id: string;
	username: string;
	created_at: string;
};

export type Persona = {
	id: string;
	name: string;
	identity: string | null;
	description: string | null;
	created_at: string;
	updated_at: string;
};

export type RecoveryCodesResponse = {
	recovery_codes: string[];
};

export type MeResponse = {
	account: Account;
	personas: Persona[];
};

export type LoginResponse = {
	account: Account;
	personas: Persona[];
};

export type PersonasResponse = {
	personas: Persona[];
};

export type RegisterResponse = {
	account: { id: string; username: string };
	recovery_codes: string[];
};

export type Notification = {
	id: string;
	type: 'identity_claim_removed' | 'password_changed' | 'password_reset' | 'recovery_codes_regenerated';
	title: string;
	body: string;
	data: Record<string, unknown>;
	read_at: string | null;
	created_at: string;
};

export type Organization = {
	id: string;
	name: string;
	created_by?: string;
	created_at: string;
	updated_at: string;
};

export type OrgMember = {
	org_id: string;
	account_id: string;
	username?: string;
	role: 'superadmin' | 'member';
	created_at: string;
};

export type OrgApp = {
	id: string;
	organization_id?: string;
	name: string;
	status: string;
	scopes: string[];
	is_public: boolean;
	redirect_uris: string[];
	created_at: string;
	updated_at: string;
};

export type OrganizationsResponse = { organizations: Organization[] };
export type OrgMembersResponse = { members: OrgMember[] };
export type OrgAppsResponse = { apps: OrgApp[] };