export type Account = {
	id: string;
	username: string;
	has_password?: boolean;
	created_at: string;
	purge_at?: string;
};

export type Persona = {
	id: string;
	name: string;
	identity_id: string | null;
	identity: string | null;
	identity_verified: boolean;
	description: string | null;
	created_at: string;
	updated_at: string;
};

// PII owned by the account first; personas point at one of these rows.
export type AccountIdentity = {
	id: string;
	value: string;
	source: 'manual' | 'google';
	status: 'pending' | 'verified';
	verified_by?: 'otp' | 'provider';
	verified_at?: string;
	auth_method_id?: string;
	created_at: string;
};

export type AuthMethod = {
	id: string;
	provider: 'password' | 'google';
	provider_subject?: string;
	email?: string;
	email_verified: boolean;
	last_used_at?: string;
	created_at: string;
};

export type RecoveryCodesResponse = {
	recovery_codes: string[];
};

export type MeResponse = {
	account: Account;
	personas: Persona[];
	identities: AccountIdentity[];
	auth_methods?: AuthMethod[];
};

export type LoginResponse = {
	account: Account;
	personas: Persona[];
	identities: AccountIdentity[];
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