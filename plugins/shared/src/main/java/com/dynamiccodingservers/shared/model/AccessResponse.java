package com.dynamiccodingservers.shared.model;

public final class AccessResponse {
    private boolean allowed;
    private boolean devAccess;

    public boolean isAllowed() {
        return allowed;
    }

    public boolean isDevAccess() {
        return devAccess;
    }
}
