export namespace models {
	
	export class ConnectionRequest {
	    deviceId: string;
	    ip: string;
	    port: string;
	    deviceName: string;
	    os: string;
	    type: string;
	    tokenForB: string;
	
	    static createFrom(source: any = {}) {
	        return new ConnectionRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.deviceId = source["deviceId"];
	        this.ip = source["ip"];
	        this.port = source["port"];
	        this.deviceName = source["deviceName"];
	        this.os = source["os"];
	        this.type = source["type"];
	        this.tokenForB = source["tokenForB"];
	    }
	}
	export class ConnectionResponse {
	    accepted: boolean;
	    tokenForA: string;
	    deviceName: string;
	    deviceId: string;
	
	    static createFrom(source: any = {}) {
	        return new ConnectionResponse(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.accepted = source["accepted"];
	        this.tokenForA = source["tokenForA"];
	        this.deviceName = source["deviceName"];
	        this.deviceId = source["deviceId"];
	    }
	}

}

