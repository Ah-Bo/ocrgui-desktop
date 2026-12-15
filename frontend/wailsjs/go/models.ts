export namespace main {
	
	export class SelectedFile {
	    name: string;
	    path: string;
	    dataUrl: string;
	
	    static createFrom(source: any = {}) {
	        return new SelectedFile(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.path = source["path"];
	        this.dataUrl = source["dataUrl"];
	    }
	}

}

