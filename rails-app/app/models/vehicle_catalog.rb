class VehicleCatalog
  CATALOG_PATH = Rails.root.join("config/vehicle_models.yml")

  def self.models
    @models ||= YAML.load_file(CATALOG_PATH).fetch("models")
  end

  def self.powertrain_for(model)
    models.fetch(model.to_s, {}).fetch("powertrain", "gas")
  end
end
